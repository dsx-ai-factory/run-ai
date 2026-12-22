/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package snapshots

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/anyworkload-controller/plugins/snapshots/profiles"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/reconcile"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	gomegatypes "github.com/onsi/gomega/types"
	kartav1alpha1 "github.com/run-ai/karta/pkg/api/runai/v1alpha1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var optIn = map[string]string{optInAnnotation: "true", profiles.Annotation: "files"}

var _ = Describe("Status", func() {
	var ctx context.Context

	BeforeEach(func() {
		ctx = context.Background()
	})

	gpu := gpuContainer("main")
	ownProfile := corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}

	// wantIssue is part of the warning; empty means no warning at all.
	DescribeTable("reports the phase and why, with a warning when an opt-in can't be honoured",
		func(karta *kartav1alpha1.Karta, workload func() *unstructured.Unstructured,
			wantPhase dromosv1alpha1.PluginPhase, wantReason, wantIssue string) {
			plugin := newPlugin(kartaStub{karta: karta}, true)
			status := &dromosv1alpha1.PluginStatus{Phase: dromosv1alpha1.PluginPhaseUnknown}
			state := reconcile.New()

			Expect(plugin.Status(ctx, runnerFor(workload()), captureClient(), status, state)).To(Succeed())

			Expect(status.Phase).To(Equal(wantPhase))
			wantEnabled := metav1.ConditionFalse
			if wantPhase == dromosv1alpha1.PluginPhaseReady {
				wantEnabled = metav1.ConditionTrue
			}
			Expect(status.Conditions).To(haveEnabled(wantEnabled, wantReason))
			issues := state.PluginIssues(plugin)
			if wantIssue == "" {
				Expect(issues).To(BeEmpty())
				return
			}
			Expect(issues).To(HaveLen(1))
			Expect(issues[0].IsCritical).To(BeFalse(), "an ineligible workload's phase must not change")
			Expect(issues[0].Error()).To(ContainSubstring(wantIssue))
			Expect(status.Conditions).To(ContainElement(HaveField("Message", ContainSubstring(wantIssue))))
		},
		Entry("not opted in", deploymentKarta(),
			func() *unstructured.Unstructured { return deployment(nil, gpu) },
			dromosv1alpha1.PluginPhaseDisabled, ReasonDisabled, ""),
		// The signal is on the workload (REQ-02-1); a pod label alone is not it.
		Entry("only a pod label", deploymentKarta(),
			func() *unstructured.Unstructured {
				return withPodLabel(deployment(nil, gpu), constants.SnapshotOptInLabel, "true")
			},
			dromosv1alpha1.PluginPhaseDisabled, ReasonDisabled, ""),
		Entry("eligible", deploymentKarta(),
			func() *unstructured.Unstructured { return deployment(optIn, gpu) },
			dromosv1alpha1.PluginPhaseReady, ReasonEnabled, ""),
		// Only the target is restored, so a sidecar keeps its own.
		Entry("a sidecar's own seccomp profile and startup probe", deploymentKarta(),
			func() *unstructured.Unstructured {
				sidecar := corev1.Container{Name: "sidecar", Image: "busybox"}
				return deployment(optIn, gpu, withStartupProbe(withSeccomp(sidecar, ownProfile)))
			},
			dromosv1alpha1.PluginPhaseReady, ReasonEnabled, ""),
		Entry("the vllm profile", deploymentKarta(),
			func() *unstructured.Unstructured {
				return deployment(map[string]string{optInAnnotation: "true", profiles.Annotation: "vllm"}, gpu)
			},
			dromosv1alpha1.PluginPhaseReady, ReasonEnabled, ""),
		Entry("the triton profile", deploymentKarta(),
			func() *unstructured.Unstructured {
				return deployment(map[string]string{optInAnnotation: "true", profiles.Annotation: "triton"}, gpu)
			},
			dromosv1alpha1.PluginPhaseReady, ReasonEnabled, ""),
		Entry("the sglang profile", deploymentKarta(),
			func() *unstructured.Unstructured {
				return deployment(map[string]string{
					optInAnnotation: "true", profiles.Annotation: "sglang", profiles.AdminKeySecretAnnotation: "sglang-admin",
				}, gpu)
			},
			dromosv1alpha1.PluginPhaseReady, ReasonEnabled, ""),
		Entry("the sglang profile without its admin key's Secret", deploymentKarta(),
			func() *unstructured.Unstructured {
				return deployment(map[string]string{optInAnnotation: "true", profiles.Annotation: "sglang"}, gpu)
			},
			dromosv1alpha1.PluginPhaseDisabled, ReasonIneligible, profiles.AdminKeySecretAnnotation),
		Entry("no profile", deploymentKarta(),
			func() *unstructured.Unstructured { return deployment(map[string]string{optInAnnotation: "true"}, gpu) },
			dromosv1alpha1.PluginPhaseDisabled, ReasonIneligible, profiles.Annotation),
		Entry("a profile it doesn't know", deploymentKarta(),
			func() *unstructured.Unstructured {
				return deployment(map[string]string{optInAnnotation: "true", profiles.Annotation: "http"}, gpu)
			},
			dromosv1alpha1.PluginPhaseDisabled, ReasonIneligible, profiles.Annotation),
		Entry("the custom profile", deploymentKarta(),
			func() *unstructured.Unstructured {
				return deployment(map[string]string{
					optInAnnotation: "true", profiles.Annotation: "custom",
					profiles.ReadyAnnotation: "http:8000/ready", profiles.ResumeAnnotation: "http:8000/resume",
				}, gpu)
			},
			dromosv1alpha1.PluginPhaseReady, ReasonEnabled, ""),
		Entry("the custom profile without a resume signal", deploymentKarta(),
			func() *unstructured.Unstructured {
				return deployment(map[string]string{
					optInAnnotation: "true", profiles.Annotation: "custom", profiles.ReadyAnnotation: "http:8000/ready",
				}, gpu)
			},
			dromosv1alpha1.PluginPhaseReady, ReasonEnabled, ""),
		Entry("the custom profile without its readiness signal", deploymentKarta(),
			func() *unstructured.Unstructured {
				return deployment(map[string]string{
					optInAnnotation: "true", profiles.Annotation: "custom", profiles.ResumeAnnotation: "http:8000/resume",
				}, gpu)
			},
			dromosv1alpha1.PluginPhaseDisabled, ReasonIneligible, profiles.ReadyAnnotation),
		Entry("the custom profile with a resume signal Snapshot couldn't use", deploymentKarta(),
			func() *unstructured.Unstructured {
				return deployment(map[string]string{
					optInAnnotation: "true", profiles.Annotation: "custom",
					profiles.ReadyAnnotation: "http:8000/ready", profiles.ResumeAnnotation: "none",
				}, gpu)
			},
			dromosv1alpha1.PluginPhaseDisabled, ReasonIneligible, profiles.ResumeAnnotation),
		Entry("two pod templates", pairKarta(),
			func() *unstructured.Unstructured { return pair(optIn, gpu) },
			dromosv1alpha1.PluginPhaseDisabled, ReasonIneligible, "2 pod templates"),
		Entry("pods cannot carry labels", bareKarta(),
			func() *unstructured.Unstructured { return bare(optIn, gpu) },
			dromosv1alpha1.PluginPhaseDisabled, ReasonIneligible, "cannot carry labels"),
		Entry("no GPU container", deploymentKarta(),
			func() *unstructured.Unstructured {
				return deployment(optIn, corev1.Container{Name: "main", Image: "busybox"})
			},
			dromosv1alpha1.PluginPhaseDisabled, ReasonIneligible, "no container requests"),
		Entry("two GPU containers", deploymentKarta(),
			func() *unstructured.Unstructured { return deployment(optIn, gpu, gpuContainer("sidecar")) },
			dromosv1alpha1.PluginPhaseDisabled, ReasonIneligible, "both request"),
		Entry("own seccomp profile", deploymentKarta(),
			func() *unstructured.Unstructured { return deployment(optIn, withSeccomp(gpu, ownProfile)) },
			dromosv1alpha1.PluginPhaseDisabled, ReasonIneligible, "seccomp"),
		Entry("own startup probe", deploymentKarta(),
			func() *unstructured.Unstructured { return deployment(optIn, withStartupProbe(gpu)) },
			dromosv1alpha1.PluginPhaseDisabled, ReasonIneligible, "startup probe"),
	)

	DescribeTable("refuses a profile the installed Snapshot is too old for",
		func(installed, profileName, wantReason, wantIssue string) {
			InstalledSnapshot = installed
			DeferCleanup(func() { InstalledSnapshot = "" })
			plugin := newPlugin(kartaStub{karta: deploymentKarta()}, true)
			workload := deployment(map[string]string{optInAnnotation: "true", profiles.Annotation: profileName}, gpu)
			status := &dromosv1alpha1.PluginStatus{Phase: dromosv1alpha1.PluginPhaseUnknown}
			state := reconcile.New()

			Expect(plugin.Status(ctx, runnerFor(workload), captureClient(), status, state)).To(Succeed())

			if wantIssue == "" {
				Expect(status.Conditions).To(haveEnabled(metav1.ConditionTrue, wantReason))
				Expect(state.PluginIssues(plugin)).To(BeEmpty())
				return
			}
			Expect(status.Phase).To(Equal(dromosv1alpha1.PluginPhaseDisabled))
			Expect(status.Conditions).To(haveEnabled(metav1.ConditionFalse, wantReason))
			Expect(status.Conditions).To(ContainElement(HaveField("Message", ContainSubstring(wantIssue))))
		},
		Entry("vllm before Snapshot called HTTP routes", "v0.2.0", "vllm",
			ReasonIneligible, "vLLM profile needs Snapshot 0.3.0 or later, and v0.2.0 is installed"),
		Entry("vllm on a release candidate of the first that does", "v0.3.0-rc.1", "vllm",
			ReasonIneligible, "v0.3.0-rc.1 is installed"),
		Entry("vllm on the first Snapshot that does", "v0.3.0", "vllm", ReasonEnabled, ""),
		Entry("vllm on a later Snapshot", "1.2.0", "vllm", ReasonEnabled, ""),
		// Every build between Snapshot's releases is v0.0.0-, whatever release it follows.
		Entry("vllm on a build of Snapshot's main branch", "v0.0.0-g232361e5", "vllm", ReasonEnabled, ""),
		Entry("vllm on a build of a Snapshot branch", "v0.0.0-feat-lifecycle-hooks-enable-g232361e5", "vllm",
			ReasonEnabled, ""),
		Entry("vllm when the operator reports no version", "", "vllm", ReasonEnabled, ""),
		Entry("vllm when what it reports is not a version", "latest", "vllm", ReasonEnabled, ""),
		Entry("files on any Snapshot", "v0.2.0", "files", ReasonEnabled, ""),
		Entry("custom before Snapshot took a workload's own signals", "v0.2.0", "custom",
			ReasonIneligible, "custom profile needs Snapshot 0.3.0 or later, and v0.2.0 is installed"),
		Entry("triton before Snapshot called HTTP routes", "v0.2.0", "triton",
			ReasonIneligible, "Triton profile needs Snapshot 0.3.0 or later, and v0.2.0 is installed"),
		Entry("sglang before Snapshot called HTTP routes", "v0.2.0", "sglang",
			ReasonIneligible, "SGLang profile needs Snapshot 0.3.0 or later, and v0.2.0 is installed"),
	)

	// The framework starts a plugin at Unknown, which holds the workload in
	// Initializing, and keeps its conditions between reconciles; a failed lookup
	// must leave neither that phase nor an earlier answer.
	It("is Disabled, with the condition Unknown, when the lookup fails", func() {
		plugin := newPlugin(kartaStub{err: errors.New("cache not synced")}, true)
		status := &dromosv1alpha1.PluginStatus{Phase: dromosv1alpha1.PluginPhaseUnknown}
		setEnabled(status, metav1.ConditionTrue, ReasonEnabled, msgEnabled)

		err := plugin.Status(ctx, runnerFor(deployment(optIn, gpu)), captureClient(), status, reconcile.New())

		Expect(err).To(HaveOccurred())
		Expect(status.Phase).To(Equal(dromosv1alpha1.PluginPhaseDisabled))
		Expect(status.Conditions).To(haveEnabled(metav1.ConditionUnknown, ReasonCheckFailed))
	})

	// The plugin runs for every workload, so one that never opted in must not get
	// an issue from a lookup it doesn't need.
	It("skips the lookup when not opted in", func() {
		plugin := newPlugin(kartaStub{err: errors.New("cache not synced")}, true)
		status := &dromosv1alpha1.PluginStatus{Phase: dromosv1alpha1.PluginPhaseUnknown}

		Expect(plugin.Status(ctx, runnerFor(deployment(nil, gpu)), captureClient(), status, reconcile.New())).To(Succeed())

		Expect(status.Phase).To(Equal(dromosv1alpha1.PluginPhaseDisabled))
		Expect(status.Conditions).To(haveEnabled(metav1.ConditionFalse, ReasonDisabled))
	})

	It("is Disabled without Snapshot, with a warning that it is not installed", func() {
		plugin := newPlugin(kartaStub{karta: deploymentKarta()}, false)
		status := &dromosv1alpha1.PluginStatus{Phase: dromosv1alpha1.PluginPhaseUnknown}
		state := reconcile.New()

		Expect(plugin.Status(ctx, runnerFor(deployment(optIn, gpu)), captureClient(), status, state)).To(Succeed())

		Expect(status.Phase).To(Equal(dromosv1alpha1.PluginPhaseDisabled))
		Expect(status.Conditions).To(haveEnabled(metav1.ConditionFalse, ReasonNotInstalled))
		issues := state.PluginIssues(plugin)
		Expect(issues).To(HaveLen(1))
		Expect(issues[0].IsCritical).To(BeFalse(), "the workload still starts, cold")
		Expect(issues[0].Error()).To(ContainSubstring(msgNotInstalled))
	})

	It("records the key of the most recently created replica, Ready or not", func() {
		older := replica("llama-old", "rs-old", 100, true)
		newer := replica("llama-new", "rs-new", 200, false)
		plugin := newPlugin(kartaStub{karta: deploymentKarta()}, true)
		status := &dromosv1alpha1.PluginStatus{Phase: dromosv1alpha1.PluginPhaseUnknown}

		Expect(plugin.Status(ctx, runnerFor(deployment(optIn, gpu)), captureClient(older, newer), status,
			reconcile.New())).To(Succeed())

		Expect(status.AdditionalInfo).NotTo(BeNil())
		Expect(status.AdditionalInfo.Raw).To(MatchJSON(`{"newestKey":"` + keyOf(newer) + `"}`))
	})

	It("keeps the recorded key while no replica runs", func() {
		plugin := newPlugin(kartaStub{karta: deploymentKarta()}, true)
		recorded := &runtime.RawExtension{Raw: []byte(`{"newestKey":"k1"}`)}
		status := &dromosv1alpha1.PluginStatus{Phase: dromosv1alpha1.PluginPhaseUnknown, AdditionalInfo: recorded}

		Expect(plugin.Status(ctx, runnerFor(deployment(optIn, gpu)), captureClient(), status,
			reconcile.New())).To(Succeed())

		Expect(status.AdditionalInfo).To(Equal(recorded))
	})

	// The framework hands Status the runner's own plugin status.
	ownStatus := func(runner *dromosv1alpha1.WorkloadRunner) *dromosv1alpha1.PluginStatus {
		if runner.Status.Plugins == nil {
			runner.Status.Plugins = map[string]*dromosv1alpha1.PluginStatus{
				PluginName: {Phase: dromosv1alpha1.PluginPhaseUnknown},
			}
		}
		return runner.Status.Plugins[PluginName]
	}

	It("is Failed, saying why, while a key in use has a failed capture", func() {
		ready := replica("llama-a", "rs-1", 100, true)
		c := captureClient(ready, jobFailed(capturedJob(keyOf(ready), false)))
		plugin := newPlugin(kartaStub{karta: deploymentKarta()}, true)
		runner := runnerFor(deployment(optIn, gpu))
		state := reconcile.New()

		Expect(plugin.Status(ctx, runner, c, ownStatus(runner), state)).To(Succeed())

		Expect(ownStatus(runner).Phase).To(Equal(dromosv1alpha1.PluginPhaseFailed))
		Expect(ownStatus(runner).Conditions).To(haveEnabled(metav1.ConditionTrue, ReasonEnabled))
		issues := state.PluginIssues(plugin)
		Expect(issues).To(HaveLen(1))
		Expect(issues[0].IsCritical).To(BeFalse(), "a failed capture leaves the workload serving")
		Expect(issues[0].Error()).To(SatisfyAll(
			ContainSubstring("snapshot capture failed"), ContainSubstring("DeadlineExceeded")))
	})

	It("is Failed for the newest key's failed capture while no replica runs", func() {
		c := captureClient(jobFailed(capturedJob("k1", false)))
		plugin := newPlugin(kartaStub{karta: deploymentKarta()}, true)
		runner := withNewestKey(runnerFor(deployment(optIn, gpu)), "k1")

		Expect(plugin.Status(ctx, runner, c, ownStatus(runner), reconcile.New())).To(Succeed())

		Expect(ownStatus(runner).Phase).To(Equal(dromosv1alpha1.PluginPhaseFailed))
	})

	DescribeTable("stays Ready",
		func(objects func() []client.Object) {
			plugin := newPlugin(kartaStub{karta: deploymentKarta()}, true)
			runner := runnerFor(deployment(optIn, gpu))
			state := reconcile.New()

			Expect(plugin.Status(ctx, runner, captureClient(objects()...), ownStatus(runner), state)).To(Succeed())

			Expect(ownStatus(runner).Phase).To(Equal(dromosv1alpha1.PluginPhaseReady))
			Expect(state.PluginIssues(plugin)).To(BeEmpty())
		},
		Entry("after a capture that succeeded", func() []client.Object {
			ready := replica("llama-a", "rs-1", 100, true)
			return []client.Object{ready, jobCaptured(capturedJob(keyOf(ready), true))}
		}),
		// The deletion drops it.
		Entry("after a failed capture of a key no longer in use", func() []client.Object {
			return []client.Object{replica("llama-a", "rs-1", 100, true), jobFailed(capturedJob("old-key", false))}
		}),
		Entry("after a failed capture being deleted", func() []client.Object {
			ready := replica("llama-a", "rs-1", 100, true)
			deleting := jobFailed(capturedJob(keyOf(ready), false))
			deleting.Finalizers = []string{"nvidia.com/snapshot-cleanup"}
			deleting.DeletionTimestamp = ptr.To(metav1.Unix(400, 0))
			return []client.Object{ready, deleting}
		}),
	)

	// A key whose snapshots the deletion dropped can come back, as on a
	// rollback, and is then captured afresh.
	It("forgets the events of a key with neither a capture nor a place in the keep-set", func() {
		current := replica("llama-new", "rs-new", 200, true)
		runner := withRecord(runnerFor(deployment(optIn, gpu)), statusInfo{
			NewestKey: keyOf(current),
			Events: map[string]keyEvents{
				keyOf(current): {Reasons: []string{eventDisabled}},
				"draining":     {Reasons: []string{eventCaptureFailed}},
				"gone":         {Reasons: []string{eventCaptured}},
			},
		})
		// The deletion has yet to drop draining's capture.
		c := captureClient(current, capturedJob("draining", true))
		plugin := newPlugin(kartaStub{karta: deploymentKarta()}, true)

		Expect(plugin.Status(ctx, runner, c, ownStatus(runner), reconcile.New())).To(Succeed())

		info := recorded(runner)
		Expect(info.Events).To(SatisfyAll(HaveKey(keyOf(current)), HaveKey("draining"), Not(HaveKey("gone"))))
		Expect(info.NewestKey).To(Equal(keyOf(current)))
	})

	It("keeps the recorded events when it records a newer key", func() {
		newer := replica("llama-new", "rs-new", 200, true)
		runner := withRecord(runnerFor(deployment(optIn, gpu)), statusInfo{
			NewestKey: "k1",
			Events:    map[string]keyEvents{keyOf(newer): {Reasons: []string{eventCaptureFailed}}},
		})
		plugin := newPlugin(kartaStub{karta: deploymentKarta()}, true)

		Expect(plugin.Status(ctx, runner, captureClient(newer), ownStatus(runner), reconcile.New())).To(Succeed())

		Expect(recorded(runner)).To(Equal(statusInfo{
			NewestKey: keyOf(newer),
			Events:    map[string]keyEvents{keyOf(newer): {Reasons: []string{eventCaptureFailed}}},
		}))
	})

	// Nothing else rewrites it, and the deletion waits for a record it can read.
	It("starts an unreadable record over from a replica's key", func() {
		newest := replica("llama-a", "rs-1", 100, true)
		plugin := newPlugin(kartaStub{karta: deploymentKarta()}, true)
		runner := withUnreadableRecord(runnerFor(deployment(optIn, gpu)))

		Expect(plugin.Status(ctx, runner, captureClient(newest), ownStatus(runner), reconcile.New())).To(Succeed())

		Expect(recorded(runner)).To(Equal(statusInfo{NewestKey: keyOf(newest)}))
	})

	// Starting over would lose the newest key, and the deletion its snapshot.
	It("leaves an unreadable record alone while no replica gives its key", func() {
		plugin := newPlugin(kartaStub{karta: deploymentKarta()}, true)
		runner := withUnreadableRecord(runnerFor(deployment(optIn, gpu)))
		unreadable := ownStatus(runner).AdditionalInfo.DeepCopy()
		state := reconcile.New()

		Expect(plugin.Status(ctx, runner, captureClient(), ownStatus(runner), state)).To(Succeed())

		Expect(ownStatus(runner).AdditionalInfo).To(Equal(unreadable))
		Expect(state.PluginIssues(plugin)).To(BeEmpty(), "the deletion reports it")
	})

	// NotInstalled is for an opt-in that can't be honoured; a workload that never
	// opted in has none, and without Snapshot that is every other workload.
	It("reports a workload that never opted in as Disabled, not NotInstalled, with no warning", func() {
		plugin := newPlugin(kartaStub{karta: deploymentKarta()}, false)
		status := &dromosv1alpha1.PluginStatus{Phase: dromosv1alpha1.PluginPhaseUnknown}
		state := reconcile.New()

		Expect(plugin.Status(ctx, runnerFor(deployment(nil, gpu)), captureClient(), status, state)).To(Succeed())

		Expect(status.Conditions).To(haveEnabled(metav1.ConditionFalse, ReasonDisabled))
		Expect(state.PluginIssues(plugin)).To(BeEmpty())
	})
})

// haveEnabled matches the SnapshotEnabled condition, which every path sets.
func haveEnabled(enabled metav1.ConditionStatus, reason string) gomegatypes.GomegaMatcher {
	return ContainElement(And(
		HaveField("Type", SnapshotEnabledConditionType),
		HaveField("Status", enabled),
		HaveField("Reason", reason),
	))
}

type kartaStub struct {
	karta *kartav1alpha1.Karta
	err   error
}

func (s kartaStub) GetKartaForGVK(context.Context, schema.GroupVersionKind) (*kartav1alpha1.Karta, error) {
	return s.karta, s.err
}

func runnerFor(workload *unstructured.Unstructured) *dromosv1alpha1.WorkloadRunner {
	raw, err := json.Marshal(workload.Object)
	Expect(err).NotTo(HaveOccurred())
	return &dromosv1alpha1.WorkloadRunner{
		ObjectMeta: metav1.ObjectMeta{Name: "llama", Namespace: "runai-proj", UID: "runner-uid"},
		Spec:       dromosv1alpha1.WorkloadRunnerSpec{Template: runtime.RawExtension{Raw: raw}},
	}
}

func deploymentKarta() *kartav1alpha1.Karta {
	return kartaWith(kartav1alpha1.ComponentDefinition{
		Name:           "deployment",
		Kind:           &kartav1alpha1.GroupVersionKind{Group: "apps", Version: "v1", Kind: "Deployment"},
		SpecDefinition: &kartav1alpha1.SpecDefinition{PodTemplateSpecPath: ptr.To(".spec.template")},
	})
}

// pairKarta is a kind with a leader and a worker template, like LeaderWorkerSet.
func pairKarta() *kartav1alpha1.Karta {
	return kartaWith(
		kartav1alpha1.ComponentDefinition{
			Name: "pair",
			Kind: &kartav1alpha1.GroupVersionKind{Group: "example.com", Version: "v1", Kind: "Pair"},
		},
		kartav1alpha1.ComponentDefinition{
			Name:           "leader",
			OwnerRef:       ptr.To("pair"),
			SpecDefinition: &kartav1alpha1.SpecDefinition{PodTemplateSpecPath: ptr.To(".spec.leader")},
		},
		kartav1alpha1.ComponentDefinition{
			Name:           "worker",
			OwnerRef:       ptr.To("pair"),
			SpecDefinition: &kartav1alpha1.SpecDefinition{PodTemplateSpecPath: ptr.To(".spec.worker")},
		},
	)
}

// bareKarta is a kind that embeds a pod spec with no metadata.
func bareKarta() *kartav1alpha1.Karta {
	return kartaWith(kartav1alpha1.ComponentDefinition{
		Name:           "bare",
		Kind:           &kartav1alpha1.GroupVersionKind{Group: "example.com", Version: "v1", Kind: "Bare"},
		SpecDefinition: &kartav1alpha1.SpecDefinition{PodSpecPath: ptr.To(".spec.podSpec")},
	})
}

func kartaWith(root kartav1alpha1.ComponentDefinition, children ...kartav1alpha1.ComponentDefinition) *kartav1alpha1.Karta {
	return &kartav1alpha1.Karta{Spec: kartav1alpha1.KartaSpec{
		StructureDefinition: kartav1alpha1.StructureDefinition{RootComponent: root, ChildComponents: children},
	}}
}

// deployment is a Deployment whose own annotations carry the opt-in, and whose
// pod template has a label of its own, so stamping can be seen to keep it.
func deployment(annotations map[string]string, containers ...corev1.Container) *unstructured.Unstructured {
	return toUnstructured(&appsv1.Deployment{
		TypeMeta:   metav1.TypeMeta{APIVersion: "apps/v1", Kind: "Deployment"},
		ObjectMeta: metav1.ObjectMeta{Name: "llama", Namespace: "runai-proj", Annotations: annotations},
		Spec: appsv1.DeploymentSpec{Template: corev1.PodTemplateSpec{
			ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": "llama"}},
			Spec:       corev1.PodSpec{Containers: containers},
		}},
	})
}

func withPodLabel(workload *unstructured.Unstructured, key, value string) *unstructured.Unstructured {
	Expect(unstructured.SetNestedField(workload.Object, value, "spec", "template", "metadata", "labels", key)).To(Succeed())
	return workload
}

func pair(annotations map[string]string, containers ...corev1.Container) *unstructured.Unstructured {
	template := toMap(&corev1.PodTemplateSpec{Spec: corev1.PodSpec{Containers: containers}})
	workload := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "example.com/v1",
		"kind":       "Pair",
		"metadata":   map[string]any{"name": "llama", "namespace": "runai-proj"},
		"spec":       map[string]any{"leader": template, "worker": runtime.DeepCopyJSON(template)},
	}}
	workload.SetAnnotations(annotations)
	return workload
}

func bare(annotations map[string]string, containers ...corev1.Container) *unstructured.Unstructured {
	workload := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "example.com/v1",
		"kind":       "Bare",
		"metadata":   map[string]any{"name": "llama", "namespace": "runai-proj"},
		"spec":       map[string]any{"podSpec": toMap(&corev1.PodSpec{Containers: containers})},
	}}
	workload.SetAnnotations(annotations)
	return workload
}

func toUnstructured(object runtime.Object) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: toMap(object)}
}

func toMap(object any) map[string]any {
	converted, err := runtime.DefaultUnstructuredConverter.ToUnstructured(object)
	Expect(err).NotTo(HaveOccurred())
	return converted
}

func gpuContainer(name string) corev1.Container {
	return corev1.Container{
		Name:  name,
		Image: "vllm/vllm-openai:v0.31.0",
		Resources: corev1.ResourceRequirements{
			Limits: corev1.ResourceList{"nvidia.com/gpu": resource.MustParse("1")},
		},
	}
}

func withSeccomp(container corev1.Container, profile corev1.SeccompProfile) corev1.Container {
	container.SecurityContext = &corev1.SecurityContext{SeccompProfile: &profile}
	return container
}

func withStartupProbe(container corev1.Container) corev1.Container {
	container.StartupProbe = &corev1.Probe{ProbeHandler: corev1.ProbeHandler{
		HTTPGet: &corev1.HTTPGetAction{Path: "/health"},
	}}
	return container
}
