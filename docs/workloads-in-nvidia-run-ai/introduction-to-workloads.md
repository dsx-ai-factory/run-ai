# Introduction to Workloads

NVIDIA Run:ai enhances visibility and simplifies [management](workloads.md), by monitoring, presenting and orchestrating all AI workloads in the clusters it is installed. Workloads are the fundamental building blocks for consuming resources, enabling AI practitioners such as researchers, data scientists and engineers to efficiently support the entire life cycle of an [AI initiative](../platform-management/aiinitiatives/adapting-ai-initiatives.md).

## Workloads Across the AI Life cycle

A typical AI initiative progresses through several key stages, each with distinct workloads and objectives. With NVIDIA Run:ai, research and engineering teams can host and manage all these workloads to achieve the following:

* **Data preparation:** Aggregating, cleaning, normalizing, and labeling data to prepare for training.
* **Training:** Conducting resource-intensive model development and iterative performance optimization.
* **Fine-tuning:** Adapting pre-trained models to domain-specific datasets while balancing efficiency and performance.
* **Inference:** Deploying models for real-time or batch predictions with a focus on low latency and high throughput.
* **Monitoring and optimization:** Ensuring ongoing performance by addressing data drift, usage patterns, and retraining as needed.

## What Is a Workload?

A workload runs in the cluster, is associated with a namespace, and operates to fulfill its targets, whether that is running to completion for a [batch job](workload-types/workload-types.md#training-scaling-resources-for-model-development), allocating resources for [experimentation](workload-types/workload-types.md#workspaces-the-experimentation-phase) in an integrated development environment (IDE)/notebook, or serving [inference](workload-types/workload-types.md#inference-deploying-and-serving-models) requests in production.

The workload, defined by the AI practitioner, consists of:

* **Container images:** This includes the application, its dependencies, and the runtime environment.
* **Compute resources:** CPU, GPU, and RAM to execute efficiently and address the workload’s needs.
* **Data & storage configuration:** The data needed for processing such as training and testing datasets or input from external databases, and the storage configuration which refers to the way this data is managed, stored and accessed.
* **Credentials:** The access to certain data sources or external services, ensuring proper authentication and authorization.

## Workload Scheduling and Orchestration

NVIDIA Run:ai’s core mission is to optimize AI resource usage at scale. This is achieved through efficient [scheduling and orchestrating](../platform-management/runai-scheduler/scheduling/how-the-scheduler-works.md) of all cluster workloads using the NVIDIA Run:ai [Scheduler](../platform-management/runai-scheduler/scheduling/concepts-and-principles.md). The Scheduler allows the prioritization of workloads across different departments and projects within the organization at large scales, based on the resource distribution set by the system administrator.

Each workload can also be tuned for how it is scheduled and placed. You can set its resource requirements, scheduling behavior, GPU sharing, and placement. See [Optimize Workload Scheduling and Placement](../platform-management/runai-scheduler/optimize-workload-scheduling-and-placement/README.md).

## Workloads in NVIDIA Run:ai

NVIDIA Run:ai supports three kinds of workloads: native workloads, supported workload types, and externally submitted Kubernetes workloads. They differ in how they are submitted and in how much of the platform they can use. For more details, see [Workload Types](workload-types/workload-types.md). For a comparison of the capabilities that each kind supports, see [Supported features](workload-types/supported-features.md).

### Native Workloads

Workspaces, Training, and Inference are the workload types built into the platform. They are submitted from the NVIDIA Run:ai UI, API, or CLI and are fully integrated with orchestration, scheduling, and policy controls. See [Native workloads](workload-types/workload-types.md#native-workloads).

### Supported Workload Types

Supported workload types are workloads from the ML and Kubernetes ecosystem that are registered in the platform through Karta and submitted as Kubernetes YAML manifests. Administrators can register additional workload types, see [Extending workload support with Karta](supported-workload-types/extending-workload-support/README.md). For more details, see the [Supported workload types overview](supported-workload-types/overview.md) and the [list of supported workload types](supported-workload-types/list-of-supported-workload-types.md).

### Externally Submitted Kubernetes Workloads

Kubernetes workloads that are submitted directly to the cluster, outside of NVIDIA Run:ai, are scheduled and monitored by the platform with a subset of the scheduling capabilities. See [Externally submitted Kubernetes workloads](workload-types/supported-features.md#externally-submitted-kubernetes-workloads).

## AI Applications

An AI application groups the workloads and other Kubernetes resources that together deliver one AI solution, such as a Retrieval-Augmented Generation (RAG) system. The workloads in an AI application are scheduled, managed, and monitored like any other workload, and NVIDIA Run:ai shows their status and resource use together at the application level. See [Introduction to AI applications](../ai-applications/introduction-to-ai-applications.md) for more details.
