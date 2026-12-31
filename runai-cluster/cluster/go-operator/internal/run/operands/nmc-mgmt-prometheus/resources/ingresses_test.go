/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

import (
	"context"
	"testing"

	prom_common "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/internal/run/operands/common/prometheus"
	runv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/common"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/global"
	internal "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1/runai-internal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	v1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestIngressResource(t *testing.T) {
	var (
		ctx         context.Context
		k8sClient   client.Client
		runaiConfig *runv1.RunaiConfig
		resource    *IngressResource
	)

	beforeEach1 := func(t *testing.T) {
		ctx = context.Background()
		k8sClient = fake.NewClientBuilder().Build()
		runaiConfig = &runv1.RunaiConfig{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-config",
				Namespace: "test-namespace",
			},
			Spec: runv1.RunaiConfigSpec{
				Global: &global.Global{},
				Internal: &internal.Internal{
					Global: &internal.Global{
						NMC: internal.NMC{
							MgmtPrometheusIngress: &common.Ingress{},
						},
					},
				},
			},
		}
		resource = NewIngressResource("test-operand", k8sClient, runaiConfig)
	}

	t.Run("Ingress Class Configuration", func(t *testing.T) {
		t.Run("when no ingress class is specified", func(t *testing.T) {
			t.Run("should default to nginx", func(t *testing.T) {
				beforeEach1(t)
				obj, err := resource.Object(ctx)
				require.NoError(t, err)

				ingress := obj.(*v1.Ingress)
				require.NotNil(t, ingress.Spec.IngressClassName)
				assert.Equal(t, "nginx", *ingress.Spec.IngressClassName)
				assert.Equal(t, "nginx", ingress.Annotations["kubernetes.io/ingress.class"])
			})
		})

		t.Run("when NMC mgmt prometheus ingress class is specified", func(t *testing.T) {
			beforeEach2 := func(t *testing.T) {
				runaiConfig.Spec.Internal.Global.NMC.MgmtPrometheusIngress = &common.Ingress{
					Class: "nmc-ingress-class",
				}
			}

			t.Run("should use the NMC ingress class", func(t *testing.T) {
				beforeEach1(t)
				beforeEach2(t)
				obj, err := resource.Object(ctx)
				require.NoError(t, err)

				ingress := obj.(*v1.Ingress)
				require.NotNil(t, ingress.Spec.IngressClassName)
				assert.Equal(t, "nmc-ingress-class", *ingress.Spec.IngressClassName)
				assert.Equal(t, "nmc-ingress-class", ingress.Annotations["kubernetes.io/ingress.class"])
			})
		})

		t.Run("when global ingress class is specified", func(t *testing.T) {
			beforeEach3 := func(t *testing.T) {
				runaiConfig.Spec.Global.Ingress = &global.Ingress{
					Class: "global-ingress-class",
				}
			}

			t.Run("should use the global ingress class", func(t *testing.T) {
				beforeEach1(t)
				beforeEach3(t)
				obj, err := resource.Object(ctx)
				require.NoError(t, err)

				ingress := obj.(*v1.Ingress)
				require.NotNil(t, ingress.Spec.IngressClassName)
				assert.Equal(t, "global-ingress-class", *ingress.Spec.IngressClassName)
				assert.Equal(t, "global-ingress-class", ingress.Annotations["kubernetes.io/ingress.class"])
			})
		})

		t.Run("when both NMC and global ingress classes are specified", func(t *testing.T) {
			beforeEach4 := func(t *testing.T) {
				runaiConfig.Spec.Internal.Global.NMC.MgmtPrometheusIngress = &common.Ingress{
					Class: "nmc-ingress-class",
				}
				runaiConfig.Spec.Global.Ingress = &global.Ingress{
					Class: "global-ingress-class",
				}
			}

			t.Run("should prefer NMC ingress class over global", func(t *testing.T) {
				beforeEach1(t)
				beforeEach4(t)
				obj, err := resource.Object(ctx)
				require.NoError(t, err)

				ingress := obj.(*v1.Ingress)
				require.NotNil(t, ingress.Spec.IngressClassName)
				assert.Equal(t, "nmc-ingress-class", *ingress.Spec.IngressClassName)
				assert.Equal(t, "nmc-ingress-class", ingress.Annotations["kubernetes.io/ingress.class"])
			})
		})

		t.Run("when NMC ingress is set but class is empty", func(t *testing.T) {
			beforeEach5 := func(t *testing.T) {
				runaiConfig.Spec.Internal.Global.NMC.MgmtPrometheusIngress = &common.Ingress{
					Class: "",
				}
				runaiConfig.Spec.Global.Ingress = &global.Ingress{
					Class: "global-ingress-class",
				}
			}

			t.Run("should fallback to global ingress class", func(t *testing.T) {
				beforeEach1(t)
				beforeEach5(t)
				obj, err := resource.Object(ctx)
				require.NoError(t, err)

				ingress := obj.(*v1.Ingress)
				require.NotNil(t, ingress.Spec.IngressClassName)
				assert.Equal(t, "global-ingress-class", *ingress.Spec.IngressClassName)
				assert.Equal(t, "global-ingress-class", ingress.Annotations["kubernetes.io/ingress.class"])
			})
		})
	})

	t.Run("Ingress Annotations", func(t *testing.T) {
		t.Run("when NMC ingress annotations are specified", func(t *testing.T) {
			beforeEach6 := func(t *testing.T) {
				runaiConfig.Spec.Internal.Global.NMC.MgmtPrometheusIngress = &common.Ingress{
					Annotations: map[string]string{
						"nmc-annotation": "nmc-value",
					},
				}
			}

			t.Run("should include NMC annotations", func(t *testing.T) {
				beforeEach1(t)
				beforeEach6(t)
				obj, err := resource.Object(ctx)
				require.NoError(t, err)

				ingress := obj.(*v1.Ingress)
				assert.Equal(t, "nmc-value", ingress.Annotations["nmc-annotation"])
			})
		})

		t.Run("when global ingress annotations are specified", func(t *testing.T) {
			beforeEach7 := func(t *testing.T) {
				runaiConfig.Spec.Global.Ingress = &global.Ingress{
					Annotations: map[string]string{
						"global-annotation": "global-value",
					},
				}
			}

			t.Run("should include global annotations", func(t *testing.T) {
				beforeEach1(t)
				beforeEach7(t)
				obj, err := resource.Object(ctx)
				require.NoError(t, err)

				ingress := obj.(*v1.Ingress)
				assert.Equal(t, "global-value", ingress.Annotations["global-annotation"])
			})
		})

		t.Run("when both NMC and global annotations are specified", func(t *testing.T) {
			beforeEach8 := func(t *testing.T) {
				runaiConfig.Spec.Internal.Global.NMC.MgmtPrometheusIngress = &common.Ingress{
					Annotations: map[string]string{
						"shared-key":     "nmc-value",
						"nmc-annotation": "nmc-value",
					},
				}
				runaiConfig.Spec.Global.Ingress = &global.Ingress{
					Annotations: map[string]string{
						"shared-key":        "global-value",
						"global-annotation": "global-value",
					},
				}
			}

			t.Run("should merge annotations with NMC taking precedence for shared keys", func(t *testing.T) {
				beforeEach1(t)
				beforeEach8(t)
				obj, err := resource.Object(ctx)
				require.NoError(t, err)

				ingress := obj.(*v1.Ingress)
				assert.Equal(t, "nmc-value", ingress.Annotations["nmc-annotation"])
				assert.Equal(t, "global-value", ingress.Annotations["global-annotation"])
				// NMC annotations are copied after global annotations, so NMC takes precedence
				assert.Equal(t, "nmc-value", ingress.Annotations["shared-key"])
			})
		})

		t.Run("when both NMC and global ingress have classes and annotations", func(t *testing.T) {
			beforeEach9 := func(t *testing.T) {
				runaiConfig.Spec.Internal.Global.NMC.MgmtPrometheusIngress = &common.Ingress{
					Class: "nmc-ingress-class",
					Annotations: map[string]string{
						"nmc-annotation": "nmc-value",
						"shared-key":     "nmc-value",
					},
				}
				runaiConfig.Spec.Global.Ingress = &global.Ingress{
					Class: "global-ingress-class",
					Annotations: map[string]string{
						"global-annotation": "global-value",
						"shared-key":        "global-value",
					},
				}
			}

			t.Run("should use NMC class and merge annotations with NMC precedence", func(t *testing.T) {
				beforeEach1(t)
				beforeEach9(t)
				obj, err := resource.Object(ctx)
				require.NoError(t, err)

				ingress := obj.(*v1.Ingress)
				// Verify NMC class takes precedence
				require.NotNil(t, ingress.Spec.IngressClassName)
				assert.Equal(t, "nmc-ingress-class", *ingress.Spec.IngressClassName)
				assert.Equal(t, "nmc-ingress-class", ingress.Annotations["kubernetes.io/ingress.class"])

				// Verify annotations are merged with NMC taking precedence
				assert.Equal(t, "nmc-value", ingress.Annotations["nmc-annotation"])
				assert.Equal(t, "global-value", ingress.Annotations["global-annotation"])
				assert.Equal(t, "nmc-value", ingress.Annotations["shared-key"])
			})
		})

		t.Run("when NMC has only annotations and global has class and annotations", func(t *testing.T) {
			beforeEach10 := func(t *testing.T) {
				runaiConfig.Spec.Internal.Global.NMC.MgmtPrometheusIngress = &common.Ingress{
					Annotations: map[string]string{
						"nmc-annotation": "nmc-value",
					},
				}
				runaiConfig.Spec.Global.Ingress = &global.Ingress{
					Class: "global-ingress-class",
					Annotations: map[string]string{
						"global-annotation": "global-value",
					},
				}
			}

			t.Run("should use global class and merge both annotations", func(t *testing.T) {
				beforeEach1(t)
				beforeEach10(t)
				obj, err := resource.Object(ctx)
				require.NoError(t, err)

				ingress := obj.(*v1.Ingress)
				// Verify global class is used when NMC class is empty
				require.NotNil(t, ingress.Spec.IngressClassName)
				assert.Equal(t, "global-ingress-class", *ingress.Spec.IngressClassName)
				assert.Equal(t, "global-ingress-class", ingress.Annotations["kubernetes.io/ingress.class"])

				// Verify both annotations are present
				assert.Equal(t, "nmc-value", ingress.Annotations["nmc-annotation"])
				assert.Equal(t, "global-value", ingress.Annotations["global-annotation"])
			})
		})

		t.Run("when NMC has class and global has only annotations", func(t *testing.T) {
			beforeEach11 := func(t *testing.T) {
				runaiConfig.Spec.Internal.Global.NMC.MgmtPrometheusIngress = &common.Ingress{
					Class: "nmc-ingress-class",
				}
				runaiConfig.Spec.Global.Ingress = &global.Ingress{
					Annotations: map[string]string{
						"global-annotation": "global-value",
					},
				}
			}

			t.Run("should use NMC class and include global annotations", func(t *testing.T) {
				beforeEach1(t)
				beforeEach11(t)
				obj, err := resource.Object(ctx)
				require.NoError(t, err)

				ingress := obj.(*v1.Ingress)
				// Verify NMC class is used
				require.NotNil(t, ingress.Spec.IngressClassName)
				assert.Equal(t, "nmc-ingress-class", *ingress.Spec.IngressClassName)
				assert.Equal(t, "nmc-ingress-class", ingress.Annotations["kubernetes.io/ingress.class"])

				// Verify global annotation is included
				assert.Equal(t, "global-value", ingress.Annotations["global-annotation"])
			})
		})

		t.Run("when NMC has empty class but annotations, and global has both", func(t *testing.T) {
			beforeEach12 := func(t *testing.T) {
				runaiConfig.Spec.Internal.Global.NMC.MgmtPrometheusIngress = &common.Ingress{
					Class: "",
					Annotations: map[string]string{
						"nmc-annotation": "nmc-value",
						"shared-key":     "nmc-value",
					},
				}
				runaiConfig.Spec.Global.Ingress = &global.Ingress{
					Class: "global-ingress-class",
					Annotations: map[string]string{
						"global-annotation": "global-value",
						"shared-key":        "global-value",
					},
				}
			}

			t.Run("should use global class but NMC annotations take precedence in merge", func(t *testing.T) {
				beforeEach1(t)
				beforeEach12(t)
				obj, err := resource.Object(ctx)
				require.NoError(t, err)

				ingress := obj.(*v1.Ingress)
				// Verify global class is used when NMC class is empty
				require.NotNil(t, ingress.Spec.IngressClassName)
				assert.Equal(t, "global-ingress-class", *ingress.Spec.IngressClassName)
				assert.Equal(t, "global-ingress-class", ingress.Annotations["kubernetes.io/ingress.class"])

				// Verify annotations are merged with NMC taking precedence
				assert.Equal(t, "nmc-value", ingress.Annotations["nmc-annotation"])
				assert.Equal(t, "global-value", ingress.Annotations["global-annotation"])
				assert.Equal(t, "nmc-value", ingress.Annotations["shared-key"])
			})
		})
	})

	t.Run("Ingress Basic Configuration", func(t *testing.T) {
		t.Run("should set correct name and namespace", func(t *testing.T) {
			beforeEach1(t)
			obj, err := resource.Object(ctx)
			require.NoError(t, err)

			ingress := obj.(*v1.Ingress)
			assert.Equal(t, "nmc-mgmt-prometheus", ingress.Name)
			assert.Equal(t, "test-namespace", ingress.Namespace)
		})

		t.Run("should configure correct host and path", func(t *testing.T) {
			beforeEach1(t)
			obj, err := resource.Object(ctx)
			require.NoError(t, err)

			ingress := obj.(*v1.Ingress)
			require.Len(t, ingress.Spec.Rules, 1)
			assert.Equal(t, prom_common.MgmtPrometheusDomain, ingress.Spec.Rules[0].Host)
			require.Len(t, ingress.Spec.Rules[0].HTTP.Paths, 1)
			assert.Equal(t, "/", ingress.Spec.Rules[0].HTTP.Paths[0].Path)
		})

		t.Run("should configure TLS", func(t *testing.T) {
			beforeEach1(t)
			obj, err := resource.Object(ctx)
			require.NoError(t, err)

			ingress := obj.(*v1.Ingress)
			require.Len(t, ingress.Spec.TLS, 1)
			assert.Contains(t, ingress.Spec.TLS[0].Hosts, prom_common.MgmtPrometheusDomain)
			assert.Equal(t, tlsSecretName, ingress.Spec.TLS[0].SecretName)
		})
	})
}
