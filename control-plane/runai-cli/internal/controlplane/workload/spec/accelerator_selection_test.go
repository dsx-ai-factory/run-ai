/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package spec

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/api"
	openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	"github.com/onsi/gomega"
	"github.com/spf13/cobra"
)

func TestAcceleratorFlags(t *testing.T) {
	for _, tc := range []struct {
		name               string
		args               []string
		accelerator, model string
	}{
		{name: "legacy"},
		{name: "case-sensitive model", args: []string{"--gpu-type", "Any"}, model: "Any"},
		{name: "NVIDIA model", args: []string{"--gpu-type", "H100"}, model: "H100"},
		{name: "any model on custom resource", args: []string{"--gpu-type", "any", "--accelerator", "vendor.example.com/fpga"}, accelerator: `{"resourceName":"vendor.example.com/fpga"}`, model: "any"},
		{name: "alternate vendor", args: []string{"--accelerator", "vendor.example/device"}, accelerator: `{"resourceName":"vendor.example/device"}`},
		{name: "explicit device label", args: []string{"--accelerator", "vendor.example/device", "--device-label-key", "lab.example/model", "--gpu-type", "Model-X"}, accelerator: `{"resourceName":"vendor.example/device","deviceLabelKey":"lab.example/model"}`, model: "Model-X"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			spec := NewTrainingSpec()
			cmd := &cobra.Command{Use: "training"}
			project := "project"
			spec.SetFlags(cmd, &project)
			g.Expect(cmd.ParseFlags(tc.args)).To(gomega.Succeed())
			result, err := spec.GenerateTrainingSpec(context.Background(), "cluster", nil)
			g.Expect(err).NotTo(gomega.HaveOccurred())
			g.Expect(result.GetGpuType()).To(gomega.Equal(tc.model))
			g.Expect(result.HasGpuType()).To(gomega.Equal(tc.model != ""))
			selection, present := result.GetAcceleratorOk()
			g.Expect(present).To(gomega.Equal(tc.accelerator != ""))
			if present {
				encoded, err := json.Marshal(selection)
				g.Expect(err).NotTo(gomega.HaveOccurred())
				g.Expect(encoded).To(gomega.MatchJSON(tc.accelerator))
			}
		})
	}
}

func TestRejectEmptyAcceleratorFlags(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"empty resource with a model", []string{"--gpu-type", "H100", "--accelerator="}},
		{"empty model", []string{"--gpu-type="}},
		{"empty key", []string{"--device-label-key="}},
		{"blank resource", []string{"--accelerator", " "}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			cmd := &cobra.Command{Use: "submit"}
			project := "project"
			NewTrainingSpec().SetFlags(cmd, &project)
			g.Expect(cmd.ParseFlags(tc.args)).To(gomega.MatchError(gomega.ContainSubstring("must not be empty")))
		})
	}
}

func TestAcceleratorCPUOnlyTrainingMaster(t *testing.T) {
	for _, tc := range []struct {
		name        string
		framework   api.Framework
		masterFlags []string
	}{
		{"MPI launcher", api.MPI, []string{"--master-cpu-core-request", "1"}},
		{"CPU-only PyTorch master", api.PyTorch, []string{"--master-gpu-devices-request", "0"}},
		{"zero memory portion", api.PyTorch, []string{"--master-gpu-memory-portion-request", "0"}},
		{"another extended resource", api.PyTorch, []string{"--master-gpu-devices-request", "0", "--master-extended-resource", "example.com/network=1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			spec := NewDistributedSpec(tc.framework)
			cmd := &cobra.Command{Use: "submit"}
			project := "project"
			spec.SetFlags(cmd, &project)
			flags := []string{"--gpu-devices-request", "1", "--gpu-type", "Model-X", "--accelerator", "vendor.example/device", "--device-label-key", "vendor.example/model"}
			g.Expect(cmd.ParseFlags(append(flags, tc.masterFlags...))).To(gomega.Succeed())
			job, err := spec.GenerateDistributedSpec(context.Background(), "cluster", nil)
			g.Expect(err).NotTo(gomega.HaveOccurred())
			g.Expect(job.Spec.GetGpuType()).To(gomega.Equal("Model-X"))
			g.Expect(job.GetMasterSpecSameAsWorker()).To(gomega.BeFalse())
			master := job.MasterSpec.Get()
			g.Expect(master).NotTo(gomega.BeNil())
			g.Expect(master.HasGpuType()).To(gomega.BeFalse())
			g.Expect(master.HasAccelerator()).To(gomega.BeFalse())
		})
	}
}

func TestMasterGPUSelectionUsesEffectiveCompute(t *testing.T) {
	for _, tc := range []struct {
		name, flag, value, computeJSON string
	}{
		{"memory portion", "--master-gpu-memory-portion-request", "0.5", `{"gpuMemoryPortionRequest":0.5}`},
		{"legacy portion", "--master-gpu-portion-request", "0.5", `{"gpuPortionRequest":0.5}`},
		{"whole GPUs", "--master-gpu-devices-request", "2", `{"gpuDevicesRequest":2}`},
		{"legacy whole GPUs", "--master-gpu-portion-request", "2", `{"gpuPortionRequest":2}`},
		{"generic resource", "--master-extended-resource", "nvidia.com/gpu=1", `{"gpuDevicesRequest":0,"extendedResources":[{"resource":"nvidia.com/gpu","quantity":"1"}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			s := NewDistributedSpec(api.PyTorch)
			cmd := &cobra.Command{Use: "submit"}
			project := "project"
			s.SetFlags(cmd, &project)
			g.Expect(cmd.ParseFlags([]string{"--gpu-type", "H100", "--accelerator", "nvidia.com/gpu", "--gpu-devices-request", "1",
				"--master-gpu-devices-request", "0", tc.flag, tc.value})).To(gomega.Succeed())
			workload, err := s.GenerateDistributedSpec(context.Background(), "cluster", nil)
			g.Expect(err).NotTo(gomega.HaveOccurred())
			master := workload.MasterSpec.Get()
			g.Expect(master).NotTo(gomega.BeNil())
			raw, err := json.Marshal(master.Compute.Get())
			g.Expect(err).NotTo(gomega.HaveOccurred())
			g.Expect(raw).To(gomega.MatchJSON(tc.computeJSON))
			g.Expect(master.GetGpuType()).To(gomega.Equal("H100"))
			g.Expect(master.Accelerator.Get()).NotTo(gomega.BeNil())
			g.Expect(master.Accelerator.Get().GetResourceName()).To(gomega.Equal("nvidia.com/gpu"))
		})
	}
}

func TestAcceleratorInferenceUpdate(t *testing.T) {
	g := gomega.NewWithT(t)
	spec := NewInferenceSpec()
	cmd := &cobra.Command{Use: "update"}
	spec.SetUpdateFlags(cmd)
	g.Expect(cmd.ParseFlags([]string{"--gpu-type", "any"})).To(gomega.Succeed())
	updated, err := spec.GenerateInferenceUpdateSpec(context.Background(), "cluster", nil)
	g.Expect(err).NotTo(gomega.HaveOccurred())
	g.Expect(updated.GetGpuType()).To(gomega.Equal("any"))
	g.Expect(updated.HasAccelerator()).To(gomega.BeFalse())
}

func TestDistributedInferenceWorkerGPUSelection(t *testing.T) {
	const selected = "--gpu-type Model-X --accelerator nvidia.com/gpu --device-label-key lab.example/model"
	const whole = `{"gpuDevicesRequest":1}`
	const zero = `{"gpuDevicesRequest":0}`
	const two = `{"gpuDevicesRequest":2}`
	const fractional = `{"gpuDevicesRequest":1,"gpuMemoryPortionRequest":0.25,"gpuMemoryPortionLimit":0.5,"gpuComputeMode":"time-slicing"}`
	const generic = `{"extendedResources":[{"resource":"nvidia.com/gpu","quantity":"1"}]}`
	checkRole := func(t *testing.T, role *openapi.DistributedInferenceLeaderWorkerSpec, name, wantCompute, wantModel string) {
		t.Helper()
		g := gomega.NewWithT(t)
		g.Expect(role).NotTo(gomega.BeNil(), name)
		compute, err := json.Marshal(role.Compute.Get())
		g.Expect(err).NotTo(gomega.HaveOccurred())
		g.Expect(compute).To(gomega.MatchJSON(wantCompute), name)
		g.Expect(role.HasGpuType()).To(gomega.Equal(wantModel != ""), name)
		g.Expect(role.GetGpuType()).To(gomega.Equal(wantModel), name)
		g.Expect(role.HasAccelerator()).To(gomega.Equal(wantModel == "Model-X"), name)
		if wantModel == "Model-X" {
			accelerator := role.GetAccelerator()
			g.Expect(accelerator.GetDeviceLabelKey()).To(gomega.Equal("lab.example/model"), name)
			g.Expect(accelerator.GetResourceName()).To(gomega.Equal("nvidia.com/gpu"), name)
		}
	}

	for _, tc := range []struct {
		name, leaderFlags, workerFlags, leaderCompute, workerCompute string
		workerModel                                                  string
	}{
		{
			name:          "inherit selection and size",
			leaderFlags:   "--gpu-devices-request 1",
			workerFlags:   "--workers 1",
			leaderCompute: whole,
			workerCompute: whole,
			workerModel:   "Model-X",
		},
		{
			name:          "inherit selection with a worker device count",
			leaderFlags:   "--gpu-devices-request 1",
			workerFlags:   "--workers 1 --worker-gpu-devices-request 2",
			leaderCompute: whole,
			workerCompute: two,
			workerModel:   "Model-X",
		},
		{
			name:          "independent worker with only an image",
			leaderFlags:   "--gpu-devices-request 1",
			workerFlags:   "--workers 1 --worker-as-leader=false --worker-image worker",
			leaderCompute: whole,
			workerCompute: "null",
		},
		{
			name:          "independent worker with its own GPU count",
			leaderFlags:   "--gpu-devices-request 1",
			workerFlags:   "--workers 1 --worker-as-leader=false --worker-gpu-devices-request 2",
			leaderCompute: whole,
			workerCompute: two,
		},
		{
			name:          "independent worker omits leader extended GPU resource",
			leaderFlags:   "--extended-resource nvidia.com/gpu=1",
			workerFlags:   "--workers 1 --worker-as-leader=false --worker-image worker",
			leaderCompute: generic,
			workerCompute: "null",
		},
		{
			name:          "explicit zero creates a worker override when a template supplies the worker count",
			leaderFlags:   "--template test-template --gpu-devices-request 1",
			workerFlags:   "--worker-gpu-devices-request 0",
			leaderCompute: whole,
			workerCompute: zero,
			workerModel:   "any",
		},
		{
			name:          "independent worker explicitly asks for zero",
			leaderFlags:   "--gpu-devices-request 1",
			workerFlags:   "--workers 1 --worker-as-leader=false --worker-gpu-devices-request 0 --worker-cpu-core-request 2",
			leaderCompute: whole,
			workerCompute: `{"gpuDevicesRequest":0,"cpuCoreRequest":2}`,
		},
		{
			name:          "CPU worker clears inherited fractional settings",
			leaderFlags:   "--gpu-devices-request 1 --gpu-memory-portion-request 0.25 --gpu-memory-portion-limit 0.5 --gpu-compute-mode time-slicing",
			workerFlags:   "--workers 1 --worker-gpu-devices-request 0",
			leaderCompute: fractional,
			workerCompute: zero,
		},
		{
			name:          "zero device override with an explicit worker GPU extended resource",
			leaderFlags:   "--template test-template --gpu-devices-request 1",
			workerFlags:   "--workers 1 --worker-gpu-devices-request 0 --worker-extended-resource nvidia.com/gpu=1",
			leaderCompute: whole,
			workerCompute: `{"gpuDevicesRequest":0,"extendedResources":[{"resource":"nvidia.com/gpu","quantity":"1"}]}`,
			workerModel:   "Model-X",
		},
		{
			name:          "template supplies workers that explicitly opt out of leader settings",
			leaderFlags:   "--template test-template --gpu-devices-request 1",
			workerFlags:   "--worker-as-leader=false",
			leaderCompute: whole,
			workerCompute: "null",
		},
		{
			name:          "independent worker preserves an unrelated network resource",
			leaderFlags:   "--extended-resource nvidia.com/gpu=1 --extended-resource example.com/network=1",
			workerFlags:   "--workers 1 --worker-as-leader=false",
			leaderCompute: `{"extendedResources":[{"resource":"nvidia.com/gpu","quantity":"1"},{"resource":"example.com/network","quantity":"1"}]}`,
			workerCompute: `{"extendedResources":[{"resource":"example.com/network","quantity":"1"}]}`,
		},
		{
			name:          "CPU worker keeps an unrelated inherited extended resource",
			leaderFlags:   "--extended-resource nvidia.com/gpu=1 --extended-resource example.com/network=1",
			workerFlags:   "--workers 1 --worker-gpu-devices-request 0",
			leaderCompute: `{"extendedResources":[{"resource":"nvidia.com/gpu","quantity":"1"},{"resource":"example.com/network","quantity":"1"}]}`,
			workerCompute: `{"gpuDevicesRequest":0,"extendedResources":[{"resource":"example.com/network","quantity":"1"}]}`,
		},
		{
			name:          "template can supply size to an inheriting worker",
			leaderFlags:   "--template test-template",
			workerFlags:   "--workers 1 --worker-image worker",
			leaderCompute: "null",
			workerCompute: "null",
			workerModel:   "Model-X",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			s := NewDistributedSpec(api.LWS)
			cmd := &cobra.Command{Use: "submit"}
			project := "project"
			s.SetFlags(cmd, &project)
			g.Expect(cmd.ParseFlags(strings.Fields(selected + " " + tc.leaderFlags + " " + tc.workerFlags))).To(gomega.Succeed())
			generated, err := s.GenerateDistributedInferenceSpec(t.Context(), "cluster", nil)
			g.Expect(err).NotTo(gomega.HaveOccurred())
			checkRole(t, generated.Leader.Get(), "leader", tc.leaderCompute, "Model-X")
			checkRole(t, generated.Worker.Get(), "worker", tc.workerCompute, tc.workerModel)
		})
	}
}

func TestWorkerZeroDevicesWithExplicitFractionalSizing(t *testing.T) {
	for _, tc := range []struct {
		name, flags, memory string
		portion             float64
	}{
		{name: "memory portion", flags: "--worker-gpu-memory-portion-request 0.5", portion: 0.5},
		{name: "VRAM", flags: "--worker-gpu-memory-request 2G", memory: "2G"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			s := NewDistributedSpec(api.LWS)
			cmd := &cobra.Command{Use: "submit"}
			project := "project"
			s.SetFlags(cmd, &project)
			g.Expect(cmd.ParseFlags(strings.Fields("--template test-template --workers 1 --gpu-type H100 --gpu-devices-request 2 --worker-gpu-devices-request 0 " + tc.flags))).To(gomega.Succeed())
			generated, err := s.GenerateDistributedInferenceSpec(t.Context(), "cluster", nil)
			g.Expect(err).NotTo(gomega.HaveOccurred())
			worker := generated.Worker.Get()
			g.Expect(worker).NotTo(gomega.BeNil())
			g.Expect(worker.GetGpuType()).To(gomega.Equal("H100"))
			compute := worker.Compute.Get()
			g.Expect(compute).NotTo(gomega.BeNil())
			g.Expect(compute.GetGpuDevicesRequest()).To(gomega.BeZero())
			g.Expect(compute.GetGpuMemoryPortionRequest()).To(gomega.Equal(tc.portion))
			g.Expect(compute.GetGpuMemoryRequest()).To(gomega.Equal(tc.memory))
		})
	}
}

func TestDistributedInferenceWorkerCount(t *testing.T) {
	for _, tc := range []struct {
		name       string
		flags      []string
		wantCount  string
		wantWorker bool
	}{
		{name: "leader-only default", wantCount: "0"},
		{name: "explicit zero without a template", flags: []string{"--workers", "0"}, wantCount: "0"},
		{name: "omitted count comes from template", flags: []string{"--template", "test-template"}, wantWorker: true},
		{name: "explicit zero overrides template", flags: []string{"--template", "test-template", "--workers", "0"}, wantCount: "0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			s := NewDistributedSpec(api.LWS)
			cmd := &cobra.Command{Use: "submit"}
			project := "project"
			s.SetFlags(cmd, &project)
			args := append([]string{"--image", "leader-image", "--gpu-type", "H100", "--gpu-devices-request", "1", "--worker-as-leader=false"}, tc.flags...)
			g.Expect(cmd.ParseFlags(args)).To(gomega.Succeed())
			generated, err := s.GenerateDistributedInferenceSpec(t.Context(), "cluster", nil)
			g.Expect(err).NotTo(gomega.HaveOccurred())
			g.Expect(generated.Leader.Get().GetGpuType()).To(gomega.Equal("H100"))
			g.Expect(generated.HasWorker()).To(gomega.Equal(tc.wantWorker))
			payload, err := json.Marshal(generated)
			g.Expect(err).NotTo(gomega.HaveOccurred())
			var wire struct {
				Workers json.RawMessage `json:"workers"`
				Worker  json.RawMessage `json:"worker"`
			}
			g.Expect(json.Unmarshal(payload, &wire)).To(gomega.Succeed())
			g.Expect(string(wire.Workers)).To(gomega.Equal(tc.wantCount))
			if tc.wantWorker {
				g.Expect(generated.Leader.Get().GetImage()).To(gomega.Equal("leader-image"))
				g.Expect(wire.Worker).To(gomega.MatchJSON(`{}`), "the template supplies the independent worker image and settings")
			}
		})
	}
}
