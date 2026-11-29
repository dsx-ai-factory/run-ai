# Optimize Workload Scheduling and Placement

Workload-level configuration lets you control what an individual workload requests from the cluster, how the NVIDIA Run:ai Scheduler prioritizes it, and where it runs. You can match each workload to its needs, for example by requesting only the CPU, memory, and GPU resources it requires, by setting how it competes for resources and whether it can be preempted, and by placing distributed workloads close together on the network. This helps improve GPU utilization across shared infrastructure, start workloads sooner, and keep their performance consistent.

These settings apply to a single workload and override the defaults for its workload type. For how scheduling works, including the concepts, prerequisites, and platform-level configuration, see [How the Scheduler works](../scheduling/how-the-scheduler-works.md) and the other [Scheduling](../scheduling/concepts-and-principles.md) pages.

Availability depends on the workload type and the submission method. For a comparison of the capabilities that each workload type supports, see [Supported features](../../../workloads-in-nvidia-run-ai/workload-types/supported-features.md).
