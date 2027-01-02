/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package utils

import (
	"context"
	"slices"
	"strings"
	"testing"

	scheme_init "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/scheme-init"
	runv1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	rclient "sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

// reversedNamespaceReader simulates a cache-backed reader whose list order differs between calls.
type reversedNamespaceReader struct {
	rclient.Reader
}

func (r reversedNamespaceReader) List(ctx context.Context, list rclient.ObjectList, opts ...rclient.ListOption) error {
	if err := r.Reader.List(ctx, list, opts...); err != nil {
		return err
	}
	if namespaces, ok := list.(*v1.NamespaceList); ok {
		slices.Reverse(namespaces.Items)
	}
	return nil
}

func TestResourceStructType(t *testing.T) {
	t.Run("should return a struct pointer's type name", func(t *testing.T) {
		pod := &v1.Pod{}

		structName := ResourceStructType(pod)

		assert.Equal(t, "Pod", structName)
	})

	t.Run("should return a struct's nil pointer type name", func(t *testing.T) {
		pod := (*v1.Pod)(nil)

		structName := ResourceStructType(pod)

		assert.Equal(t, "Pod", structName)
	})
}

func newProjectNamespacesClient() rclient.Client {
	return fake.NewClientBuilder().WithScheme(scheme_init.Scheme()).Build()
}

func TestListProjectsNamespacesNames(t *testing.T) {
	t.Run("should return a list of runai project namespaces", func(t *testing.T) {
		k8s := newProjectNamespacesClient()
		require.NoError(t, k8s.Create(context.Background(), &v1.Namespace{
			ObjectMeta: metav1.ObjectMeta{
				Name: "test-runai",
				Labels: map[string]string{
					"runai/queue": "test",
				},
			},
		}))
		ns, err := ListProjectsNamespacesNames(context.Background(), k8s)
		require.NoError(t, err)
		assert.Contains(t, ns, "test-runai")
	})

	t.Run("should return names sorted regardless of the order the reader lists them in", func(t *testing.T) {
		k8s := newProjectNamespacesClient()
		for _, name := range []string{"b-project", "c-project", "a-project"} {
			require.NoError(t, k8s.Create(context.Background(), &v1.Namespace{
				ObjectMeta: metav1.ObjectMeta{
					Name:   name,
					Labels: map[string]string{"runai/queue": name},
				},
			}))
		}

		for _, reader := range []rclient.Reader{k8s, reversedNamespaceReader{Reader: k8s}} {
			ns, err := ListProjectsNamespacesNames(context.Background(), reader)
			require.NoError(t, err)
			assert.Equal(t, []string{"a-project", "b-project", "c-project"}, ns)
		}
	})

	t.Run("should return an empty slice when no project namespaces exist", func(t *testing.T) {
		k8s := newProjectNamespacesClient()
		ns, err := ListProjectsNamespacesNames(context.Background(), k8s)
		require.NoError(t, err)
		assert.Empty(t, ns)
	})
}

func newHTTPProxyRunaiConfig() *runv1.RunaiConfig {
	runaiConfig := GetDefaultRunaiConfig()
	runaiConfig.Spec.Global.HTTPProxy.Enabled = true
	runaiConfig.Spec.Global.HTTPProxy.TLSCertSecret = &v1.SecretKeySelector{
		LocalObjectReference: v1.LocalObjectReference{Name: "awesome-tls-secret"},
		Key:                  "tls.crt",
	}
	return runaiConfig
}

func TestUtils(t *testing.T) {
	t.Run("volumeMountsForHTTPProxy", func(t *testing.T) {
		runaiConfig := newHTTPProxyRunaiConfig()
		volumeMount := VolumeMountsForHTTPProxy(runaiConfig)
		require.NotEmpty(t, volumeMount)
		assert.EqualValues(t, runaiConfig.Spec.Global.HTTPProxy.ConfigMapName, volumeMount[0].Name)
	})

	t.Run("volumesForHTTPProxy", func(t *testing.T) {
		runaiConfig := newHTTPProxyRunaiConfig()
		volume := VolumesForHTTPProxy(runaiConfig)
		require.NotEmpty(t, volume)
		assert.EqualValues(t, runaiConfig.Spec.Global.HTTPProxy.ConfigMapName, volume[0].Name)
	})
}

func TestMapToArgFormat(t *testing.T) {
	t.Run("should join a map to multi-valued arg format", func(t *testing.T) {
		m := map[string]string{
			"foo": "bar",
			"bar": "baz",
			"baz": "foo",
		}

		arg := MapToArgFormat(m)
		splitArgs := strings.Split(arg, ",")

		assert.Len(t, splitArgs, len(m))
		assert.Contains(t, splitArgs, "foo=bar")
		assert.Contains(t, splitArgs, "bar=baz")
		assert.Contains(t, splitArgs, "baz=foo")
	})
}

func TestGetImageTag(t *testing.T) {
	t.Run("should return tag for simple image:tag reference", func(t *testing.T) {
		tag, err := GetImageTag("kubeflow/training-operator:v1-3f15cb8")
		require.NoError(t, err)
		assert.Equal(t, "v1-3f15cb8", tag)
	})

	t.Run("should return tag when image has registry with port (host:port/path/image:tag)", func(t *testing.T) {
		image := "test-registry:8281/kubeflow/training-v1/training-operator:v1-3f15cb8"
		tag, err := GetImageTag(image)
		require.NoError(t, err)
		assert.Equal(t, "v1-3f15cb8", tag)
	})

	t.Run("should return tag when tag contains colons", func(t *testing.T) {
		tag, err := GetImageTag("repo/image:tag:with:colons")
		require.NoError(t, err)
		assert.Equal(t, "colons", tag)
	})

	t.Run("should return error when image has registry with port but no tag", func(t *testing.T) {
		_, err := GetImageTag("myregistry:5000/myimage")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cannot determine image")
	})

	t.Run("should return error when image has no tag", func(t *testing.T) {
		_, err := GetImageTag("kubeflow/training-operator")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cannot determine image")
	})

	t.Run("should return error when image has no tag but colon", func(t *testing.T) {
		_, err := GetImageTag("kubeflow/training-operator:")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cannot determine image")
	})

	t.Run("should return error for empty image string", func(t *testing.T) {
		_, err := GetImageTag("")
		require.Error(t, err)
	})
}
