/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package mnnvl

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	nvapi "github.com/NVIDIA/k8s-dra-driver-gpu/api/nvidia.com/resource/v1beta1"
	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/reconcile"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/testutil"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/plugins/nodeaffinity"
	. "github.com/onsi/gomega"
	kartav1alpha1 "github.com/run-ai/karta/pkg/api/runai/v1alpha1"
	kartaresource "github.com/run-ai/karta/pkg/resource"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

const dynamoNameField = "name"

// Paths match the Dynamo Kartas in control-plane/workloads/pkg/database/go_migrations/ri/source.
func dynamoKarta(beta bool) *kartav1alpha1.Karta {
	if beta {
		return &kartav1alpha1.Karta{Spec: kartav1alpha1.KartaSpec{StructureDefinition: kartav1alpha1.StructureDefinition{
			RootComponent: kartav1alpha1.ComponentDefinition{Name: "dynamographdeployment", Kind: &kartav1alpha1.GroupVersionKind{
				Group: "nvidia.com", Version: "v1beta1", Kind: "DynamoGraphDeployment",
			}},
			ChildComponents: []kartav1alpha1.ComponentDefinition{{
				Name: "component", OwnerRef: ptr.To("dynamographdeployment"),
				InstanceIdPath:  ptr.To(".spec.components[] | .name"),
				ScaleDefinition: &kartav1alpha1.ScaleDefinition{ReplicasPath: ptr.To(`.spec.components[] | (.replicas // 1) * (if .multinode == null then 1 else (.multinode.nodeCount // 2) end)`)},
				SpecDefinition:  &kartav1alpha1.SpecDefinition{PodTemplateSpecPath: ptr.To(".spec.components[] | .podTemplate")},
			}},
		}}}
	}

	version := "v1alpha1"
	prefix := ".spec.services | .[]"
	podPrefix := prefix + " | .extraPodSpec"
	containerPath := podPrefix + ".mainContainer"
	instancePath := ".spec.services | to_entries[] | .key"
	replicasPath := ".spec.services[] | (.replicas // 1) * (.multinode.nodeCount // 1)"
	resourcesPath := ptr.To(prefix + " | .resources")
	labelsPath := prefix + " | .labels"
	return &kartav1alpha1.Karta{Spec: kartav1alpha1.KartaSpec{StructureDefinition: kartav1alpha1.StructureDefinition{
		RootComponent: kartav1alpha1.ComponentDefinition{Name: "dynamographdeployment", Kind: &kartav1alpha1.GroupVersionKind{Group: "nvidia.com", Version: version, Kind: "DynamoGraphDeployment"}},
		ChildComponents: []kartav1alpha1.ComponentDefinition{{Name: "service", OwnerRef: ptr.To("dynamographdeployment"), InstanceIdPath: ptr.To(instancePath),
			ScaleDefinition: &kartav1alpha1.ScaleDefinition{ReplicasPath: ptr.To(replicasPath)},
			SpecDefinition: &kartav1alpha1.SpecDefinition{FragmentedPodSpecDefinition: &kartav1alpha1.FragmentedPodSpecDefinition{
				LabelsPath: ptr.To(labelsPath), ResourcesPath: resourcesPath, ContainerPath: ptr.To(containerPath), ResourceClaimsPath: ptr.To(podPrefix + ".resourceClaims"),
				NodeAffinityPath: ptr.To(podPrefix + ".affinity.nodeAffinity"), PodAffinityPath: ptr.To(podPrefix + ".affinity.podAffinity"),
			}},
		}},
	}}}
}

func dynamoResource(t *testing.T, beta bool, worker string) *unstructured.Unstructured {
	t.Helper()
	field, version, frontend := "services", "v1alpha1", `{"replicas":1,"resources":{"limits":{"gpu":"0"}},"extraPodSpec":{"mainContainer":{"image":"frontend","resources":{"limits":{"cpu":"1"}}}}}`
	if beta {
		field, version, frontend = "components", "v1beta1", `{"replicas":1,"podTemplate":{"spec":{"containers":[{"name":"main","image":"frontend","resources":{"limits":{"cpu":"1"}}}]}}}`
	}
	obj := &unstructured.Unstructured{}
	data := fmt.Sprintf(`{
		"apiVersion": "nvidia.com/%s",
		"kind": "DynamoGraphDeployment",
		"metadata": {"name": "probe", "namespace": "runai-test"},
		"spec": {"%s": {"frontend": %s, "w": %s}}
	}`, version, field, frontend, worker)
	NewWithT(t).Expect(json.Unmarshal([]byte(data), &obj.Object)).To(Succeed())
	if beta {
		components := obj.Object["spec"].(map[string]interface{})["components"].(map[string]interface{})
		frontend := components["frontend"].(map[string]interface{})
		frontend[dynamoNameField] = "frontend"
		worker := components["w"].(map[string]interface{})
		worker[dynamoNameField] = "w"
		obj.Object["spec"].(map[string]interface{})["components"] = []interface{}{frontend, worker}
	}
	return obj
}

func dynamoComponent(t *testing.T, obj *unstructured.Unstructured, beta bool, name string) map[string]interface{} {
	t.Helper()
	if beta {
		components, _, err := unstructured.NestedSlice(obj.Object, "spec", "components")
		NewWithT(t).Expect(err).NotTo(HaveOccurred())
		for _, component := range components {
			if component.(map[string]interface{})[dynamoNameField] == name {
				return component.(map[string]interface{})
			}
		}
		t.Fatalf("component %s not found", name)
	}
	component, _, err := unstructured.NestedMap(obj.Object, "spec", "services", name)
	NewWithT(t).Expect(err).NotTo(HaveOccurred())
	return component
}

func TestDynamoComputeDomain(t *testing.T) {
	for _, elastic := range []bool{false, true} {
		name := "static"
		if elastic {
			name = "elastic"
		}
		t.Run(name, func(t *testing.T) {
			g := NewWithT(t)
			ctx := context.Background()
			obj := dynamoResource(t, false, `{"replicas":1,"multinode":{"nodeCount":2},"resources":{"limits":{"gpu":"1"}},"extraPodSpec":{"mainContainer":{"image":"worker"}}}`)
			runner := newTestRunner(testWorkloadName, testNamespace, newMnnvlConfig(dromosv1alpha1.MnnvlModeRequired, testGPULabel))
			cl := testutil.WithSSASupport(fake.NewClientBuilder().WithScheme(scheme.Scheme).Build())
			state := reconcile.New()
			g.Expect(newTestPlugin(elastic).HandleAdditionalResources(ctx, runner, obj, dynamoKarta(false), cl, state)).To(Succeed())
			g.Expect(state.Issues()).To(BeEmpty())
			domains := &nvapi.ComputeDomainList{}
			g.Expect(cl.List(ctx, domains)).To(Succeed())
			g.Expect(domains.Items).To(HaveLen(1))
			want := 2
			if elastic {
				want = 0
			}
			g.Expect(domains.Items[0].Spec.NumNodes).To(Equal(want))
		})
	}
}

func TestDynamoClaimRoundTrip(t *testing.T) {
	cases := []struct {
		name, worker          string
		beta, containerClaims bool
	}{
		{"alpha service GPU", `{
  "replicas": 1,
  "multinode": {
    "nodeCount": 2
  },
  "resources": {
    "limits": {
      "gpu": "1"
    },
    "claims": [
      {
        "name": "existing-service"
      }
    ]
  },
  "extraPodSpec": {
    "mainContainer": {
      "image": "worker"
    }
  }
}`, false, false},
		{"alpha main claims override", `{
  "replicas": 1,
  "multinode": {
    "nodeCount": 2
  },
  "resources": {
    "limits": {
      "gpu": "1"
    },
    "claims": [
      {
        "name": "existing-service"
      }
    ]
  },
  "extraPodSpec": {
    "mainContainer": {
      "image": "worker",
      "resources": {
        "claims": [
          {
            "name": "existing-main"
          }
        ]
      }
    }
  }
}`, false, true},
		{"alpha without main container", `{"replicas":1,"multinode":{"nodeCount":2},"resources":{"limits":{"gpu":"1"},"claims":[{"name":"existing-service"}]}}`, false, false},
		{"alpha service and main GPU inherit service claims", `{
  "replicas": 1,
  "multinode": {
    "nodeCount": 2
  },
  "resources": {
    "limits": {
      "gpu": "1"
    },
    "claims": [
      {
        "name": "existing-service"
      }
    ]
  },
  "extraPodSpec": {
    "mainContainer": {
      "image": "worker",
      "resources": {
        "limits": {
          "nvidia.com/gpu": "1"
        }
      }
    }
  }
}`, false, true},
		{"alpha main GPU", `{
  "replicas": 1,
  "multinode": {
    "nodeCount": 2
  },
  "extraPodSpec": {
    "mainContainer": {
      "image": "worker",
      "resources": {
        "limits": {
          "nvidia.com/gpu": "1"
        },
        "claims": [
          {
            "name": "existing-main"
          }
        ]
      }
    }
  }
}`, false, true},
		{"beta main GPU", `{
  "replicas": 1,
  "multinode": {
    "nodeCount": 2
  },
  "podTemplate": {
    "spec": {
      "schedulingGroup": {"podGroupName": "model-group"},
      "containers": [
        {
          "name": "main",
          "image": "worker",
          "resources": {
            "limits": {
              "nvidia.com/gpu": "1"
            },
            "claims": [
              {
                "name": "existing-main"
              }
            ]
          }
        }
      ]
    }
  }
}`, true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			ctx := context.Background()
			obj := dynamoResource(t, tc.beta, tc.worker)
			podPath := []string{"extraPodSpec"}
			if tc.beta {
				podPath = []string{"podTemplate", "spec"}
			}
			originalFrontend := dynamoComponent(t, obj, tc.beta, "frontend")
			originalWorker := dynamoComponent(t, obj, tc.beta, "w")
			originalObject := obj.DeepCopy().Object
			plugin := newTestPlugin(false)
			runner := newTestRunner(testWorkloadName, testNamespace, newMnnvlConfig(dromosv1alpha1.MnnvlModeRequired, testGPULabel))
			for range 2 {
				state := reconcile.New()
				g.Expect(plugin.MutateResource(ctx, runner, obj, dynamoKarta(tc.beta), state)).To(Succeed())
				g.Expect(state.Issues()).To(BeEmpty())
				assertNoIntroducedNulls(t, originalObject, obj.Object, "")
				count, err := plugin.calculateNumNodes(ctx, obj, dynamoKarta(tc.beta))
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(count).To(Equal(2))
				worker := dynamoComponent(t, obj, tc.beta, "w")
				labelPath := []string{"labels"}
				if tc.beta {
					labelPath = []string{"podTemplate", "metadata", "labels"}
				}
				workerLabels, _, err := unstructured.NestedStringMap(worker, labelPath...)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(workerLabels).To(HaveKeyWithValue(WorkloadNameLabel, runner.Name))
				pod, _, err := unstructured.NestedMap(worker, podPath...)
				g.Expect(err).NotTo(HaveOccurred())
				if tc.beta {
					g.Expect(pod["schedulingGroup"]).To(Equal(map[string]interface{}{"podGroupName": "model-group"}))
				}
				claims, _, err := unstructured.NestedSlice(pod, "resourceClaims")
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(claims).To(Equal([]interface{}{
					map[string]interface{}{
						dynamoNameField:             getResourceClaimName(),
						"resourceClaimTemplateName": composeResourceClaimTemplateName(testWorkloadName, workloadRunnerInitials),
					},
				}))
				g.Expect(pod["affinity"]).NotTo(BeNil())
				if !tc.beta {
					if originalResources, ok := originalWorker["resources"].(map[string]interface{}); ok {
						resources, _, err := unstructured.NestedMap(worker, "resources")
						g.Expect(err).NotTo(HaveOccurred())
						g.Expect(resources["limits"]).To(Equal(originalResources["limits"]))
						g.Expect(resources["claims"]).To(Equal([]interface{}{map[string]interface{}{dynamoNameField: "existing-service"}, map[string]interface{}{dynamoNameField: getResourceClaimName()}}))
					} else {
						g.Expect(worker["resources"]).To(BeNil())
					}
					_, hadMain, _ := unstructured.NestedMap(originalWorker, "extraPodSpec", "mainContainer")
					_, hasMain, _ := unstructured.NestedMap(worker, "extraPodSpec", "mainContainer")
					g.Expect(hasMain).To(Equal(hadMain))
				}
				if tc.containerClaims {
					var container map[string]interface{}
					if tc.beta {
						container = pod["containers"].([]interface{})[0].(map[string]interface{})
					} else {
						container = pod["mainContainer"].(map[string]interface{})
					}
					var parsed corev1.Container
					g.Expect(runtime.DefaultUnstructuredConverter.FromUnstructured(container, &parsed)).To(Succeed())
					inheritedClaim := "existing-main"
					if tc.name == "alpha service and main GPU inherit service claims" {
						inheritedClaim = "existing-service"
					}
					g.Expect(parsed.Resources.Claims).To(Equal([]corev1.ResourceClaim{{Name: inheritedClaim}, {Name: getResourceClaimName()}}))
					g.Expect(parsed.Image).To(Equal("worker"))
					g.Expect(parsed.Resources.Limits).NotTo(HaveKey(corev1.ResourceName("gpu")))
				}
				frontend := dynamoComponent(t, obj, tc.beta, "frontend")
				frontendLabels, _, err := unstructured.NestedStringMap(frontend, labelPath...)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(frontendLabels).NotTo(HaveKey(WorkloadNameLabel))
				frontendPod, _, err := unstructured.NestedMap(frontend, podPath...)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(frontendPod["resourceClaims"]).To(BeNil())
				affinity, _, err := unstructured.NestedMap(frontendPod, "affinity")
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(affinity["nodeAffinity"]).To(BeNil())
				g.Expect(affinity["podAffinity"]).To(BeNil())
				originalPod, _, err := unstructured.NestedMap(originalFrontend, podPath...)
				g.Expect(err).NotTo(HaveOccurred())
				containerKey := "mainContainer"
				if tc.beta {
					containerKey = "containers"
				}
				// Compare typed containers to ignore Karta's existing JSON defaulting.
				var before, after corev1.Container
				beforeContainer, afterContainer := originalPod[containerKey], frontendPod[containerKey]
				if tc.beta {
					beforeContainer = beforeContainer.([]interface{})[0]
					afterContainer = afterContainer.([]interface{})[0]
				}
				g.Expect(runtime.DefaultUnstructuredConverter.FromUnstructured(beforeContainer.(map[string]interface{}), &before)).To(Succeed())
				g.Expect(runtime.DefaultUnstructuredConverter.FromUnstructured(afterContainer.(map[string]interface{}), &after)).To(Succeed())
				g.Expect(after).To(Equal(before))
			}
		})
	}
}

// A nil lookup cannot distinguish absence from an explicit null rejected by a CRD.
func assertNoIntroducedNulls(t *testing.T, original, updated interface{}, path string) {
	t.Helper()
	switch value := updated.(type) {
	case map[string]interface{}:
		before, _ := original.(map[string]interface{})
		for key, child := range value {
			old, existed := before[key]
			if child == nil && !existed {
				t.Errorf("introduced null at %s/%s", path, key)
			}
			assertNoIntroducedNulls(t, old, child, path+"/"+key)
		}
	case []interface{}:
		before, _ := original.([]interface{})
		for index, child := range value {
			var old interface{}
			if index < len(before) {
				old = before[index]
			}
			assertNoIntroducedNulls(t, old, child, fmt.Sprintf("%s/%d", path, index))
		}
	}
}

func TestDynamoCPUAfterWorker(t *testing.T) {
	for _, beta := range []bool{false, true} {
		t.Run(fmt.Sprintf("beta=%t", beta), func(t *testing.T) {
			g := NewWithT(t)
			ctx := context.Background()
			worker := `{"replicas":1,"multinode":{"nodeCount":2},"resources":{"limits":{"gpu":"1"}}}`
			if beta {
				worker = `{"replicas":1,"multinode":{"nodeCount":2},"podTemplate":{"spec":{"containers":[{"name":"main","resources":{"limits":{"nvidia.com/gpu":"1"}}}]}}}`
			}
			obj := dynamoResource(t, beta, worker)
			spec := obj.Object["spec"].(map[string]interface{})
			if beta {
				components := spec["components"].([]interface{})
				components[0], components[1] = components[1], components[0]
			} else {
				services := spec["services"].(map[string]interface{})
				services["zfrontend"] = services["frontend"]
				delete(services, "frontend")
			}
			original := obj.DeepCopy().Object
			plugin := newTestPlugin(false)
			runner := newTestRunner(testWorkloadName, testNamespace, newMnnvlConfig(dromosv1alpha1.MnnvlModeRequired, testGPULabel))
			for range 2 {
				state := reconcile.New()
				g.Expect(plugin.MutateResource(ctx, runner, obj, dynamoKarta(beta), state)).To(Succeed())
				g.Expect(state.Issues()).To(BeEmpty())
				assertNoIntroducedNulls(t, original, obj.Object, "")
				count, err := plugin.calculateNumNodes(ctx, obj, dynamoKarta(beta))
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(count).To(Equal(2))
			}
		})
	}
}

func TestRemoveIntroducedNullFields(t *testing.T) {
	for _, tc := range []struct{ name, original, updated, want string }{
		{"preserve new empty selector", `{}`, `{"selector":{}}`, `{"selector":{}}`},
		{"new empty parents", `{}`, `{"affinity":{"nodeAffinity":null,"podAffinity":null},"resourceClaims":null}`, `{}`},
		{"existing empty parent", `{"affinity":{}}`, `{"affinity":{"nodeAffinity":null,"podAffinity":null}}`, `{"affinity":{}}`},
		{"explicit null parent", `{"affinity":null}`, `{"affinity":{"nodeAffinity":null,"podAffinity":null}}`, `{"affinity":null}`},
		{"explicit null field", `{"resourceClaims":null}`, `{"resourceClaims":null,"resources":null}`, `{"resourceClaims":null}`},
		{
			"preserve new nonnull values",
			`{}`,
			`{"affinity":{"nodeAffinity":{"requiredDuringSchedulingIgnoredDuringExecution":{"nodeSelectorTerms":[]}},"podAffinity":null},"resources":{}}`,
			`{"affinity":{"nodeAffinity":{"requiredDuringSchedulingIgnoredDuringExecution":{"nodeSelectorTerms":[]}}},"resources":{}}`,
		},
		{
			"preserve array ordering",
			`{"components":[{"name":"worker"},{"name":"frontend"}]}`,
			`{"components":[{"name":"worker","resourceClaims":[{"name":"compute-domain"}]},{"name":"frontend","resourceClaims":null,"affinity":{"nodeAffinity":null}}]}`,
			`{"components":[{"name":"worker","resourceClaims":[{"name":"compute-domain"}]},{"name":"frontend"}]}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			var original, updated, want interface{}
			g.Expect(json.Unmarshal([]byte(tc.original), &original)).To(Succeed())
			g.Expect(json.Unmarshal([]byte(tc.updated), &updated)).To(Succeed())
			g.Expect(json.Unmarshal([]byte(tc.want), &want)).To(Succeed())
			removeIntroducedNullFields(original, updated, false)
			g.Expect(updated).To(Equal(want))
			removeIntroducedNullFields(original, updated, false)
			g.Expect(updated).To(Equal(want))
		})
	}
}

func TestDynamoV1beta1OptionalFrontendTemplates(t *testing.T) {
	for _, tc := range []struct {
		name     string
		template string
	}{
		{name: "omitted"},
		{name: "null", template: "null"},
		{name: "metadata only", template: `{"metadata":{"labels":{"app":"frontend"}}}`},
		{name: "no main container", template: `{"spec":{"containers":[{"name":"sidecar","image":"metrics:test"}]}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			obj := dynamoResource(t, true, `{"replicas":1,"podTemplate":{"spec":{"containers":[{"name":"main","image":"worker:test","resources":{"limits":{"nvidia.com/gpu":"1"}}}]}}}`)
			components := obj.Object["spec"].(map[string]interface{})["components"].([]interface{})
			frontend := components[0].(map[string]interface{})
			delete(frontend, "podTemplate")
			if tc.template != "" {
				var template interface{}
				g.Expect(json.Unmarshal([]byte(tc.template), &template)).To(Succeed())
				frontend["podTemplate"] = template
			}
			original := obj.DeepCopy()
			runner := newTestRunner(testWorkloadName, testNamespace, newMnnvlConfig(dromosv1alpha1.MnnvlModeRequired, testGPULabel))
			for range 2 {
				state := reconcile.New()
				g.Expect(newTestPlugin(false).MutateResource(context.Background(), runner, obj, dynamoKarta(true), state)).To(Succeed())
				g.Expect(state.Issues()).To(BeEmpty())
				g.Expect(dynamoComponent(t, obj, true, "frontend")).To(Equal(dynamoComponent(t, original, true, "frontend")))
			}
		})
	}
}

func TestMNNVLKeepsNullOnlyCleanupForOtherWorkloads(t *testing.T) {
	for _, kind := range []kartav1alpha1.GroupVersionKind{
		{Group: "apps", Version: "v1", Kind: "Deployment"},
		{Group: "batch", Version: "v1", Kind: "Job"},
	} {
		t.Run(kind.Kind, func(t *testing.T) {
			g := NewWithT(t)
			obj := &unstructured.Unstructured{}
			g.Expect(json.Unmarshal([]byte(`{"metadata":{"name":"cpu","namespace":"test"},"spec":{"template":{"spec":{"containers":[{"name":"main","image":"cpu:test"}]}}}}`), &obj.Object)).To(Succeed())
			obj.SetAPIVersion(kind.Group + "/" + kind.Version)
			obj.SetKind(kind.Kind)
			definition := &kartav1alpha1.Karta{Spec: kartav1alpha1.KartaSpec{StructureDefinition: kartav1alpha1.StructureDefinition{
				RootComponent: kartav1alpha1.ComponentDefinition{
					Name: "workload", Kind: &kind,
					SpecDefinition: &kartav1alpha1.SpecDefinition{PodTemplateSpecPath: ptr.To(".spec.template")},
				},
			}}}
			runner := newTestRunner(testWorkloadName, testNamespace, newMnnvlConfig(dromosv1alpha1.MnnvlModeRequired, testGPULabel))
			state := reconcile.New()
			g.Expect(newTestPlugin(false).MutateResource(context.Background(), runner, obj, definition, state)).To(Succeed())
			g.Expect(state.Issues()).To(BeEmpty())
			containers, _, err := unstructured.NestedSlice(obj.Object, "spec", "template", "spec", "containers")
			g.Expect(err).NotTo(HaveOccurred())
			g.Expect(containers).To(HaveLen(1))
			g.Expect(containers[0].(map[string]interface{})).To(HaveKeyWithValue("resources", map[string]interface{}{}))
		})
	}
}

func TestDynamoWithoutGPUsSkipsComputeDomain(t *testing.T) {
	for _, beta := range []bool{false, true} {
		for _, elastic := range []bool{false, true} {
			t.Run(fmt.Sprintf("beta=%t/elastic=%t", beta, elastic), func(t *testing.T) {
				g := NewWithT(t)
				ctx := context.Background()
				worker := `{"replicas":1,"resources":{"limits":{"gpu":"0"}},"extraPodSpec":{"mainContainer":{"image":"worker"}}}`
				if beta {
					worker = `{"replicas":1,"podTemplate":{"spec":{"containers":[{"name":"main","image":"worker","resources":{"limits":{"cpu":"1"}}}]}}}`
				}
				obj := dynamoResource(t, beta, worker)
				runner := newTestRunner(testWorkloadName, testNamespace, newMnnvlConfig(dromosv1alpha1.MnnvlModeRequired, testGPULabel))
				cl := testutil.WithSSASupport(fake.NewClientBuilder().WithScheme(scheme.Scheme).Build())
				plugin := newTestPlugin(elastic)
				state := reconcile.New()
				g.Expect(plugin.HandleAdditionalResources(ctx, runner, obj, dynamoKarta(beta), cl, state)).To(Succeed())
				g.Expect(state.Issues()).To(BeEmpty())
				domains := &nvapi.ComputeDomainList{}
				g.Expect(cl.List(ctx, domains)).To(Succeed())
				g.Expect(domains.Items).To(BeEmpty())

				g.Expect(plugin.MutateResource(ctx, runner, obj, dynamoKarta(beta), state)).To(Succeed())
				g.Expect(state.Issues()).To(BeEmpty())
				for _, name := range []string{"frontend", "w"} {
					component := dynamoComponent(t, obj, beta, name)
					path := []string{"extraPodSpec", "resourceClaims"}
					if beta {
						path = []string{"podTemplate", "spec", "resourceClaims"}
					}
					claims, _, err := unstructured.NestedSlice(component, path...)
					g.Expect(err).NotTo(HaveOccurred())
					g.Expect(claims).To(BeEmpty())
				}
			})
		}
	}
}

func TestDynamoWithoutGPUsAndMNNVLDisabled(t *testing.T) {
	for _, mode := range []dromosv1alpha1.MnnvlMode{"", dromosv1alpha1.MnnvlModeNone} {
		t.Run(string(mode), func(t *testing.T) {
			g := NewWithT(t)
			ctx := context.Background()
			obj := dynamoResource(t, false, `{"replicas":1,"extraPodSpec":{"mainContainer":{"image":"worker"}}}`)
			runner := newTestRunner(testWorkloadName, testNamespace, nil)
			if mode != "" {
				runner = newTestRunner(testWorkloadName, testNamespace, newMnnvlConfig(mode, testGPULabel))
			}
			cl := testutil.WithSSASupport(fake.NewClientBuilder().WithScheme(scheme.Scheme).Build())
			state := reconcile.New()
			plugin := newTestPlugin(false)
			g.Expect(plugin.HandleAdditionalResources(ctx, runner, obj, dynamoKarta(false), cl, state)).To(Succeed())
			g.Expect(state.Issues()).To(BeEmpty())
		})
	}
}

// The fixture is exported from source.BuildDynamoGraphDeploymentV1beta1 in workloads.
func dynamoV1beta1Karta(t *testing.T) *kartav1alpha1.Karta {
	t.Helper()
	data, err := os.ReadFile("testdata/dynamo-v1beta1-karta.json")
	if err != nil {
		t.Fatal(err)
	}
	var definition kartav1alpha1.Karta
	if err := json.Unmarshal(data, &definition); err != nil {
		t.Fatal(err)
	}
	return &definition
}

func TestDynamoRoleTemplates(t *testing.T) {
	definition := dynamoV1beta1Karta(t)
	for _, tc := range []struct {
		name, worker string
		nodes        int
	}{
		{
			name:   "shared multinode template",
			worker: `{"replicas":2,"multinode":{"nodeCount":3},"podTemplate":{"spec":{"containers":[{"name":"main","image":"worker:test","resources":{"limits":{"nvidia.com/gpu":"1"}}}]}}}`,
			nodes:  6,
		},
		{
			name: "role-only GPU templates",
			worker: `{"replicas":1,"multinode":{"nodeCount":2},"roles":[
				{"name":"leader","replicas":1,"podTemplate":{"spec":{"containers":[{"name":"main","image":"leader:test","resources":{"limits":{"nvidia.com/gpu":"1"}}}]}}},
				{"name":"worker","replicas":1,"podTemplate":{"spec":{"containers":[{"name":"main","image":"worker:test","resources":{"limits":{"nvidia.com/gpu":"1"}}}]}}}
			]}`,
			nodes: 2,
		},
		{
			name: "GPU workers and CPU leader with replica defaults",
			worker: `{"replicas":2,"multinode":{"nodeCount":4},"roles":[
				{"name":"leader","podTemplate":{"spec":{"containers":[{"name":"main","image":"leader:test"}]}}},
				{"name":"worker","podTemplate":{"spec":{"containers":[{"name":"main","image":"worker:test","resources":{"limits":{"nvidia.com/gpu":"1"}}}]}}}
			]}`,
			nodes: 6,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			ctx := context.Background()
			obj := dynamoResource(t, true, tc.worker)
			original := obj.DeepCopy()
			plugin := newTestPlugin(false)
			runner := newTestRunner(testWorkloadName, testNamespace, newMnnvlConfig(dromosv1alpha1.MnnvlModeRequired, testGPULabel))
			cl := testutil.WithSSASupport(fake.NewClientBuilder().WithScheme(scheme.Scheme).Build())
			state := reconcile.New()
			g.Expect(plugin.HandleAdditionalResources(ctx, runner, obj, definition, cl, state)).To(Succeed())
			g.Expect(state.Issues()).To(BeEmpty())
			domains := &nvapi.ComputeDomainList{}
			g.Expect(cl.List(ctx, domains)).To(Succeed())
			g.Expect(domains.Items).To(HaveLen(1))
			g.Expect(domains.Items[0].Spec.NumNodes).To(Equal(tc.nodes))
			for range 2 {
				g.Expect(plugin.MutateResource(ctx, runner, obj, definition, state)).To(Succeed())
				g.Expect(state.Issues()).To(BeEmpty())
				worker := dynamoComponent(t, obj, true, "w")
				roles, hasRoles := worker["roles"].([]interface{})
				if hasRoles {
					g.Expect(worker).NotTo(HaveKey("podTemplate"))
				} else {
					roles = []interface{}{map[string]interface{}{"podTemplate": worker["podTemplate"]}}
				}
				for _, role := range roles {
					value := role.(map[string]interface{})
					var template corev1.PodTemplateSpec
					g.Expect(runtime.DefaultUnstructuredConverter.FromUnstructured(value["podTemplate"].(map[string]interface{}), &template)).To(Succeed())
					if !hasGPUResources(template.Spec.Containers[0].Resources) {
						g.Expect(template.Spec.ResourceClaims).To(BeEmpty())
						continue
					}
					g.Expect(template.Spec.ResourceClaims).To(HaveLen(1))
					g.Expect(template.Spec.Containers[0].Resources.Claims).To(HaveLen(1))
					g.Expect(template.Spec.ResourceClaims[0].ResourceClaimTemplateName).To(Equal(ptr.To("cd-wlr-" + runner.Name)))
				}
				g.Expect(dynamoComponent(t, obj, true, "frontend")).To(Equal(dynamoComponent(t, original, true, "frontend")))
				assertNoIntroducedNulls(t, original.Object, obj.Object, "")
			}
		})
	}
}

func TestDynamoWithMNNVLDisabled(t *testing.T) {
	definition := dynamoV1beta1Karta(t)
	for _, tc := range []struct {
		name, worker string
		instances    int
	}{
		{
			name:      "single-node shared template",
			worker:    `{"replicas":1,"podTemplate":{"metadata":{"labels":{"original":"preserved"}},"spec":{"containers":[{"name":"main","image":"worker:test","resources":{"limits":{"nvidia.com/gpu":"1"}}}]}}}`,
			instances: 2,
		},
		{
			name:      "multinode shared template",
			worker:    `{"replicas":1,"multinode":{"nodeCount":2},"podTemplate":{"spec":{"containers":[{"name":"main","image":"worker:test","resources":{"limits":{"nvidia.com/gpu":"1"}}}]}}}`,
			instances: 3,
		},
		{
			name: "role-only GPU templates",
			worker: `{"replicas":1,"multinode":{"nodeCount":2},"roles":[
				{"name":"leader","replicas":1,"podTemplate":{"spec":{"containers":[{"name":"main","image":"leader:test","resources":{"limits":{"nvidia.com/gpu":"1"}}}]}}},
				{"name":"worker","replicas":1,"podTemplate":{"spec":{"containers":[{"name":"main","image":"worker:test","resources":{"limits":{"nvidia.com/gpu":"1"}}}]}}}
			]}`,
			instances: 3,
		},
	} {
		for _, mode := range []struct {
			name   string
			config *dromosv1alpha1.MnnvlConfig
		}{
			{name: "MNNVL omitted"},
			{name: "MNNVL None", config: newMnnvlConfig(dromosv1alpha1.MnnvlModeNone)},
		} {
			t.Run(tc.name+"/"+mode.name, func(t *testing.T) {
				g := NewWithT(t)
				ctx := context.Background()
				obj := dynamoResource(t, true, tc.worker)
				original := obj.DeepCopy()
				runner := newTestRunner(testWorkloadName, testNamespace, mode.config)
				cl := testutil.WithSSASupport(fake.NewClientBuilder().WithScheme(scheme.Scheme).Build())
				state := reconcile.New()
				plugin := newTestPlugin(false)
				for range 2 {
					g.Expect(plugin.HandleAdditionalResources(ctx, runner, obj, definition, cl, state)).To(Succeed())
					g.Expect(plugin.MutateResource(ctx, runner, obj, definition, state)).To(Succeed())
					g.Expect(state.Issues()).To(BeEmpty())
					g.Expect(obj.Object).To(Equal(original.Object))
				}
				domains := &nvapi.ComputeDomainList{}
				g.Expect(cl.List(ctx, domains)).To(Succeed())
				g.Expect(domains.Items).To(BeEmpty())

				// A regular Karta-based mutation must still reach every pod recipe.
				if runner.Spec.Instructions == nil {
					runner.Spec.Instructions = &dromosv1alpha1.Instructions{}
				}
				runner.Spec.Instructions.NodeAffinity = &dromosv1alpha1.NodeAffinityConfig{NodeAffinity: &corev1.NodeAffinity{
					RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{NodeSelectorTerms: []corev1.NodeSelectorTerm{{
						MatchExpressions: []corev1.NodeSelectorRequirement{{Key: "kubernetes.io/os", Operator: corev1.NodeSelectorOpIn, Values: []string{"linux"}}},
					}}},
				}}
				for range 2 {
					g.Expect(nodeaffinity.NewPlugin(nil).MutateResource(ctx, runner, obj, definition, state)).To(Succeed())
					g.Expect(state.Issues()).To(BeEmpty())
				}
				component, err := kartaresource.NewComponentFactoryFromObject(definition, obj).GetComponent("component")
				g.Expect(err).NotTo(HaveOccurred())
				instances, err := component.GetExtractedInstances(ctx)
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(instances).To(HaveLen(tc.instances))
				for _, instance := range instances {
					spec := instance.PodTemplateSpec.Spec
					g.Expect(spec.ResourceClaims).To(BeEmpty())
					g.Expect(spec.Containers[0].Resources.Claims).To(BeEmpty())
					g.Expect(spec.Affinity.NodeAffinity).To(Equal(runner.Spec.Instructions.NodeAffinity.NodeAffinity))
				}
				if tc.name == "role-only GPU templates" {
					g.Expect(dynamoComponent(t, obj, true, "w")).NotTo(HaveKey("podTemplate"))
				}
			})
		}
	}
}
