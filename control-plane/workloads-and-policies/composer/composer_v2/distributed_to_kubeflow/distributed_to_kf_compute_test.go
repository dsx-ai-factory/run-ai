/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package distributed_to_kubeflow

import (
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/composer"
	workloadsApi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	. "github.com/onsi/ginkgo/v2"
)

var computeTests = []TableEntry{
	Entry("cpu memory request syntax", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_MPI,
		workerSpecFname: "cpu_memory_req_syntax",
		expectedError:   "cpuMemoryRequest does not comply with k8s resource units rules",
	}),

	Entry("cpu request negative", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_XG_BOOST,
		workerSpecFname: "cpu_core_req_negative",
		expectedError:   "compute.cpuCoreRequest must be no less than zero",
	}),

	Entry("cpu limit negative", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_JAX,
		workerSpecFname: "cpu_core_limit_negative",
		expectedError:   "compute.cpuCoreLimit must be no less than zero",
	}),

	Entry("cpu memory limit syntax", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_MPI,
		workerSpecFname: "cpu_memory_limit_syntax",
		expectedError:   "cpuMemoryLimit does not comply with k8s resource units rules",
	}),

	Entry("cpu memory limit negative", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_PY_TORCH,
		workerSpecFname: "cpu_memory_limit_negative",
		expectedError:   "cpuMemoryLimit must be no less than zero",
	}),

	Entry("cpu memory request negative", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_TF,
		workerSpecFname: "cpu_memory_req_negative",
		expectedError:   "compute.cpuMemoryRequest must be no less than zero",
	}),

	Entry("cpu memory request vs limit error", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_XG_BOOST,
		workerSpecFname: "cpu_memory_limit_error",
		expectedError:   "cpuMemoryLimit (10000000) should be no less than cpuMemoryRequest (11000000)",
	}),

	Entry("cpu core request vs limit error", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_JAX,
		workerSpecFname: "cpu_core_limit_error",
		expectedError:   "cpuCoreLimit (0.5) should be no less than cpuCoreRequest (1.0)",
	}),

	Entry("multiple_gpus", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_PY_TORCH,
		workerSpecFname: "multiple_gpus",
		expectedFname:   "multiple_gpus_pytorch",
	}),

	Entry("gpu portion req negative", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_PY_TORCH,
		workerSpecFname: "gpu_portion_req_negative",
		expectedError:   "compute.gpuPortionRequest must be greater than zero",
	}),

	Entry("gpu portion limit negative", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_TF,
		workerSpecFname: "gpu_portion_limit_negative",
		expectedError:   "compute.gpuPortionLimit must be greater than zero",
	}),

	Entry("gpu portion - no portion", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_XG_BOOST,
		workerSpecFname: "gpu_portion_no_portion",
		expectedError:   "compute.gpuPortionRequest is mandatory when gpuRequestType is portion",
	}),

	Entry("gpu portion - request vs limit error", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_JAX,
		workerSpecFname: "gpu_portion_limit_error",
		expectedError:   "gpuPortionLimit should be no less than gpuPortionRequest",
	}),

	Entry("one_gpu", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_PY_TORCH,
		workerSpecFname: "one_gpu",
		expectedFname:   "one_gpu_pytorch",
	}),

	Entry("gpu_multiple", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_PY_TORCH,
		workerSpecFname: "gpu_multiple",
		expectedFname:   "gpu_multiple_pytorch",
	}),

	Entry("gpu memory no memory", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_TF,
		workerSpecFname: "gpu_memory_no_memory",
		expectedError:   "compute.gpuMemoryRequest is mandatory when gpuRequestType is memory",
	}),

	Entry("gpu memory negative", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_XG_BOOST,
		workerSpecFname: "gpu_memory_negative",
		expectedError:   "compute.gpuMemoryRequest must be greater than zero",
	}),

	Entry("gpu memory limit negative", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_JAX,
		workerSpecFname: "gpu_memory_limit_negative",
		expectedError:   "compute.gpuMemoryLimit must be greater than zero",
	}),

	Entry("gpu memory request vs limit err", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_MPI,
		workerSpecFname: "gpu_memory_limit_error",
		expectedError:   "gpuMemoryLimit should be no less than gpuMemoryRequest",
	}),

	Entry("gpu memory request syntax", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_PY_TORCH,
		workerSpecFname: "gpu_memory_req_syntax",
		expectedError:   "gpuMemoryRequest does not comply with k8s resource units rules",
	}),

	Entry("gpu memory limit syntax", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_TF,
		workerSpecFname: "gpu_memory_limit_syntax",
		expectedError:   "gpuMemoryLimit does not comply with k8s resource units rules",
	}),

	// Positive tests for gpu memory & portion request+limit against the two
	// cluster-version paths. In PyTorch (and other kubeflow frameworks) the
	// container name is the framework name (e.g. "pytorch"), so both Master
	// and Worker templates carry the same annotation key. On >= 3.0.0 the
	// composer emits nvidia.com/container.pytorch.gpu-memory.limit and
	// kai.scheduler/container.pytorch.gpu-memory.portion.limit per-template;
	// on < 3.0.0 it falls back to the legacy RUNAI_GPU_*_LIMIT env vars on
	// each replica's container.
	Entry("gpu memory request and limit", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_PY_TORCH,
		workerSpecFname: "gpu_memory_req_and_limit",
		expectedFname:   "gpu_memory_req_and_limit_pytorch",
		expectedRequirements: composer.WorkloadRequirements{
			GpuOptimization: true,
		},
	}),

	Entry("gpu memory request and limit (legacy env, cluster < 3.0)", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_PY_TORCH,
		workerSpecFname: "gpu_memory_req_and_limit",
		expectedFname:   "gpu_memory_req_and_limit_pytorch_legacy_env",
		clusterVersion:  "2.99.99",
		expectedRequirements: composer.WorkloadRequirements{
			GpuOptimization: true,
		},
	}),

	Entry("gpu portion request and limit", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_PY_TORCH,
		workerSpecFname: "gpu_portion_req_and_limit",
		expectedFname:   "gpu_portion_req_and_limit_pytorch",
		expectedRequirements: composer.WorkloadRequirements{
			GpuOptimization: true,
		},
	}),

	Entry("gpu portion request and limit (legacy env, cluster < 3.0)", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_PY_TORCH,
		workerSpecFname: "gpu_portion_req_and_limit",
		expectedFname:   "gpu_portion_req_and_limit_pytorch_legacy_env",
		clusterVersion:  "2.99.99",
		expectedRequirements: composer.WorkloadRequirements{
			GpuOptimization: true,
		},
	}),

	Entry("submitting a workload with gpuMemoryRequest of 0 or below would fail", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_XG_BOOST,
		workerSpecFname: "gpu_memory_request_of_0",
		expectedError:   "compute.gpuMemoryRequest must be greater than zero",
	}),

	Entry("memory with 2 devices request", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_JAX,
		noMaster:        true,
		workerSpecFname: "compute_memory_2_devices_req",
		expectedFname:   "compute_memory_2_devices_req_jax",
	}),

	Entry("PyTorch master and worker request memory on two GPUs (legacy annotation)", ComposerTest{
		framework:              workloadsApi.DISTRIBUTEDFRAMEWORK_PY_TORCH,
		workerSpecFname:        "gpu_memory_two_devices",
		masterSpecSameAsWorker: true,
		expectedFname:          "gpu_memory_two_devices_pytorch_legacy",
		clusterVersion:         "2.99.99",
	}),

	Entry("PyTorch master and worker request a portion of two GPUs", ComposerTest{
		framework:              workloadsApi.DISTRIBUTEDFRAMEWORK_PY_TORCH,
		workerSpecFname:        "gpu_portion_two_devices",
		masterSpecSameAsWorker: true,
		expectedFname:          "gpu_portion_two_devices_pytorch",
	}),

	Entry("portion with 2 devices request", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_MPI,
		workerSpecFname: "compute_portion_2_devices_req",
		masterSpecFname: "master_no_gpu",
		expectedFname:   "compute_portion_2_devices_req_mpi",
	}),

	Entry("conflicting portion memory", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_PY_TORCH,
		workerSpecFname: "compute_conflicting_portion_memory",
		expectedError:   "compute.gpuPortionRequest and gpuMemoryRequest are mutually exclusive",
	}),

	Entry("ext_resources", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_TF,
		workerSpecFname: "ext_resources",
		expectedFname:   "ext_resources_tf",
	}),

	Entry("ext_resources_no_quantity", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_XG_BOOST,
		workerSpecFname: "ext_resources_no_quantity",
		expectedError:   "compute.extendedResources: quantity is not provided",
	}),

	Entry("ext_resources_syntax", ComposerTest{
		framework:       workloadsApi.DISTRIBUTEDFRAMEWORK_JAX,
		workerSpecFname: "ext_resources_syntax",
		expectedError:   "malformed quantity: quantities must match the regular expression",
	}),
}
