/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	startMilliCpus   = 1000
	startMemoryBytes = 1073741824 // 1Gi
	draStatusPodUID  = "pod-uid"
)

// podStatusReader serves one Pod whose status is the given JSON, as the API server returns it.
type podStatusReader struct {
	uid        string
	statusJSON string
	err        error
	reads      int
}

func (r *podStatusReader) Get(_ context.Context, key client.ObjectKey, obj client.Object, _ ...client.GetOption) error {
	r.reads++
	if r.err != nil {
		return r.err
	}
	var status map[string]interface{}
	if err := json.Unmarshal([]byte(r.statusJSON), &status); err != nil {
		return err
	}
	obj.(*unstructured.Unstructured).Object = map[string]interface{}{
		"apiVersion": "v1",
		"kind":       "Pod",
		"metadata":   map[string]interface{}{"name": key.Name, "namespace": key.Namespace, "uid": r.uid},
		"status":     status,
	}
	return nil
}

func (r *podStatusReader) List(context.Context, client.ObjectList, ...client.ListOption) error {
	return errors.New("not used")
}

func newStartingAllocation() *ResourcesInfo {
	return &ResourcesInfo{CpuMilliCores: startMilliCpus, CpuMemoryBytes: startMemoryBytes}
}

func TestAddDRANodeAllocatableResources(t *testing.T) {
	for _, tc := range []struct {
		name       string
		statusJSON string
		wantMilli  float64
		wantBytes  float64
	}{
		{
			name: "Kubernetes 1.36 field with 4 CPUs and 8Gi: adds them to the 1 CPU and 1Gi of the spec",
			statusJSON: `{"nodeAllocatableResourceClaimStatuses":[
				{"resourceClaimName":"c","containers":["c"],"resources":{"cpu":"4","memory":"8Gi"}}]}`,
			wantMilli: 5000,
			wantBytes: 9663676416,
		},
		{
			name: "Kubernetes 1.37 field with a mapping of 4 CPUs and 2Gi: adds them to the 1 CPU and 1Gi of the spec",
			statusJSON: `{"nodeAllocatableResourceClaimStatuses":[
				{"resourceClaimName":"c","containers":["c"],
				 "mapping":[{"name":"cpu","quantity":"4"},{"name":"memory","quantity":"2Gi"}]}]}`,
			wantMilli: 5000,
			wantBytes: 3221225472,
		},
		{
			name: "Later field with a mapping of 2 CPUs and 4Gi: adds them to the 1 CPU and 1Gi of the spec",
			statusJSON: `{"additionalNodeAllocatableResources":[
				{"source":{"apiGroup":"resource.k8s.io","kind":"ResourceClaim","name":"c"},"containers":["c"],
				 "mapping":[{"name":"cpu","quantity":"2"},{"name":"memory","quantity":"4Gi"}]}]}`,
			wantMilli: 3000,
			wantBytes: 5368709120,
		},
		{
			name: "Two claims of 2 CPUs and 500m: adds 2500m and leaves memory unchanged",
			statusJSON: `{"nodeAllocatableResourceClaimStatuses":[
				{"resources":{"cpu":"2"}},{"resources":{"cpu":"500m"}}]}`,
			wantMilli: 3500,
			wantBytes: startMemoryBytes,
		},
		{
			name:       "Status without the field: leaves the allocation unchanged",
			statusJSON: `{"phase":"Running"}`,
			wantMilli:  startMilliCpus,
			wantBytes:  startMemoryBytes,
		},
		{
			name:       "Claim that only maps hugepages: leaves CPU and memory unchanged",
			statusJSON: `{"nodeAllocatableResourceClaimStatuses":[{"resources":{"hugepages-2Mi":"1Gi"}}]}`,
			wantMilli:  startMilliCpus,
			wantBytes:  startMemoryBytes,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			allocated := newStartingAllocation()
			pod := newDRATestPod()
			pod.UID = draStatusPodUID
			reader := &podStatusReader{uid: draStatusPodUID, statusJSON: tc.statusJSON}

			err := AddDRANodeAllocatableResources(context.Background(), pod, running, reader, allocated)

			if err != nil {
				t.Fatal(err)
			}
			if allocated.CpuMilliCores != tc.wantMilli || allocated.CpuMemoryBytes != tc.wantBytes {
				t.Fatalf("got %vm CPU and %v bytes, want %vm and %v bytes",
					allocated.CpuMilliCores, allocated.CpuMemoryBytes, tc.wantMilli, tc.wantBytes)
			}
		})
	}
}

func TestAddDRANodeAllocatableResourcesDoesNotReadWhenThereIsNothingToAdd(t *testing.T) {
	podWithoutClaims := newDRATestPod()
	podWithoutClaims.Spec.ResourceClaims = nil

	for _, tc := range []struct {
		name  string
		pod   *corev1.Pod
		phase PodDetailedPhase
	}{
		{name: "Pod without claims", pod: podWithoutClaims, phase: running},
		{name: "Pod that is not scheduled yet", pod: newDRATestPod(), phase: pending},
		{name: "Succeeded Pod", pod: newDRATestPod(), phase: succeeded},
	} {
		t.Run(tc.name+": does not read the Pod and leaves the allocation unchanged", func(t *testing.T) {
			allocated := newStartingAllocation()
			reader := &podStatusReader{statusJSON: `{"nodeAllocatableResourceClaimStatuses":[{"resources":{"cpu":"4"}}]}`}

			if err := AddDRANodeAllocatableResources(context.Background(), tc.pod, tc.phase, reader, allocated); err != nil {
				t.Fatal(err)
			}
			if reader.reads != 0 {
				t.Fatalf("expected no read, got %d", reader.reads)
			}
			if allocated.CpuMilliCores != startMilliCpus || allocated.CpuMemoryBytes != startMemoryBytes {
				t.Fatalf("got %+v, want the starting allocation", *allocated)
			}
		})
	}

	t.Run("No reader: leaves the allocation unchanged", func(t *testing.T) {
		allocated := newStartingAllocation()
		if err := AddDRANodeAllocatableResources(context.Background(), newDRATestPod(), running, nil, allocated); err != nil {
			t.Fatal(err)
		}
		if allocated.CpuMilliCores != startMilliCpus || allocated.CpuMemoryBytes != startMemoryBytes {
			t.Fatalf("got %+v, want the starting allocation", *allocated)
		}
	})
}

func TestAddDRANodeAllocatableResourcesFailures(t *testing.T) {
	t.Run("Read fails: returns the error and leaves the allocation unchanged", func(t *testing.T) {
		allocated := newStartingAllocation()
		readErr := fmt.Errorf("connection refused")
		reader := &podStatusReader{err: readErr}

		err := AddDRANodeAllocatableResources(context.Background(), newDRATestPod(), running, reader, allocated)

		if !errors.Is(err, readErr) {
			t.Fatalf("expected the read error, got %v", err)
		}
		if allocated.CpuMilliCores != startMilliCpus || allocated.CpuMemoryBytes != startMemoryBytes {
			t.Fatalf("got %+v, want the starting allocation", *allocated)
		}
	})

	t.Run("Another pod took the name of the pod: returns an error and leaves the allocation unchanged", func(t *testing.T) {
		allocated := newStartingAllocation()
		pod := newDRATestPod()
		pod.UID = draStatusPodUID
		reader := &podStatusReader{
			uid:        "replacement-pod-uid",
			statusJSON: `{"nodeAllocatableResourceClaimStatuses":[{"resources":{"cpu":"4"}}]}`,
		}

		err := AddDRANodeAllocatableResources(context.Background(), pod, running, reader, allocated)

		if err == nil {
			t.Fatal("expected an error")
		}
		if allocated.CpuMilliCores != startMilliCpus || allocated.CpuMemoryBytes != startMemoryBytes {
			t.Fatalf("got %+v, want the starting allocation", *allocated)
		}
	})

	t.Run("Pod no longer exists: succeeds and leaves the allocation unchanged", func(t *testing.T) {
		allocated := newStartingAllocation()
		reader := &podStatusReader{err: apierrors.NewNotFound(corev1.Resource("pods"), "p")}

		if err := AddDRANodeAllocatableResources(context.Background(), newDRATestPod(), running, reader, allocated); err != nil {
			t.Fatal(err)
		}
		if allocated.CpuMilliCores != startMilliCpus || allocated.CpuMemoryBytes != startMemoryBytes {
			t.Fatalf("got %+v, want the starting allocation", *allocated)
		}
	})

	t.Run("Quantity that cannot be parsed: returns an error and leaves the allocation unchanged", func(t *testing.T) {
		allocated := newStartingAllocation()
		reader := &podStatusReader{statusJSON: `{"nodeAllocatableResourceClaimStatuses":[{"resources":{"cpu":"lots"}}]}`}

		err := AddDRANodeAllocatableResources(context.Background(), newDRATestPod(), running, reader, allocated)

		if err == nil {
			t.Fatal("expected an error")
		}
		if allocated.CpuMilliCores != startMilliCpus || allocated.CpuMemoryBytes != startMemoryBytes {
			t.Fatalf("got %+v, want the starting allocation", *allocated)
		}
	})
}
