# Introduction to Workflows

A workflow is a set of dependent CPU and GPU tasks that NVIDIA Run:ai runs as one unit, in the order that their dependencies require. It brings multi-stage AI pipelines, such as data preparation, simulation, synthetic data generation, distributed training, evaluation, and post-processing, under the same projects, quotas, and priorities as the rest of your workloads.

Workflows are backed by [Argo Workflows](https://argo-workflows.readthedocs.io/). You describe the workflow in NVIDIA Run:ai terms (groups, tasks, and reusable profiles), and NVIDIA Run:ai translates it into an Argo Workflow and manages the supporting scheduling and networking resources.

<Note>

**Note**

Workflows are supported via API and CLI.

</Note>

## Why Use Workflows

A pipeline can be submitted to NVIDIA Run:ai as an Argo Workflow in the same way as any other supported workload type. In that case, you write the raw Argo YAML, you create and manage supporting resources such as pod groups and services yourself, and NVIDIA Run:ai shows the whole pipeline as a single workload. To see which step failed, you inspect the tasks and logs with Argo or Kubernetes tooling.

A native workflow removes this work:

* **No Argo YAML** - You describe groups, tasks, and dependencies in a short specification. NVIDIA Run:ai generates the Argo Workflow and the resources around it.
* **Visibility for every task** - Each task is visible as a workload of its own, with its own status, resources, and logs, so you can find a failed step without leaving NVIDIA Run:ai.
* **Scheduling that fits the pipeline** - The tasks of a group are scheduled together, so cooperating tasks, such as a simulator and the server that it talks to, start together or not at all. A group can also use Synchronized Start, which makes the commands of all its tasks begin at the same time. It is optional and is not enabled by default. Tasks in a group can reach each other: each task has its own DNS name, and the other tasks of the group receive it in an environment variable.
* **The right hardware for each step** - Each task references its own compute profile. A pipeline can run a GPU step next to CPU-only steps, and a group can use its own node pool. All the tasks of a group run on the same node pool, so the hardware that they need must be available in that pool.
* **Data passed between tasks** - A task writes its output files to a storage, and later tasks read them, without copy scripts in your commands. See [Workflows](workflows.md#data-inputs-and-outputs).
* **Efficient use of the cluster** - Independent groups run in parallel, and a group runs only when the groups it depends on have succeeded. If a group fails, the groups that depend on it do not start and do not consume resources.
* **Retries per task** - You can set how many times a task is retried and which exit codes count as success or as a reason to retry, so a transient failure does not fail the whole pipeline. A task can also be retried when it is preempted, if its retry limit is above 0. See [Workflows](workflows.md#retries-and-exit-codes).
* **Governance by default** - The project's quota and priority apply to every task, and access is controlled with a dedicated permission set.

## When to Use a Workflow

Use a workflow when your job is made of several steps that depend on each other or that must run together. The following examples show two typical shapes:

* **Steps that run together** - Evaluating a robot policy in simulation runs a policy server and a simulator at the same time, and the two talk to each other. When the simulator finishes, a last step collects the results and saves them to storage. Place the server and the simulator in one group so that they are scheduled together, and the collection step in a second group that depends on it.
* **Many steps that run in order** - Turning videos into training data can be a pipeline of many steps, most of them on GPUs and a few on CPUs only. Two lines of work run side by side, and a later step waits for several earlier steps before it starts. Each step is a task, the lines of work are separate groups, and the later step is in a group that depends on the others.

For a single training or inference job, use the workload types that NVIDIA Run:ai provides for them. See [Workload types and features](../workloads-in-nvidia-run-ai/workload-types/supported-workload-types.md).

## How a Workflow Is Represented

The following table describes how a workflow appears in NVIDIA Run:ai.

| Element | Description |
| ------- | ----------- |
| Workflow | The whole submission. It is listed as a workload of type `Workflow` in the [Workloads](../workloads-in-nvidia-run-ai/workloads.md) list and is submitted into a project. |
| Group | A set of tasks that are scheduled together (gang scheduling). A group starts only after the groups that it depends on (`dependsOn`) succeed, and it can run on its own node pool. A group can have a leader, the main task, that ends the group when it ends. |
| Task | One container with its image, command, arguments, and environment variables, that references a compute profile. Each attempt of a task is listed as a workload of type `Task`. |

## Workflows and Workload Types

A workflow is its own object in NVIDIA Run:ai, with its own API and its own permission set. When it runs, NVIDIA Run:ai translates it into an Argo Workflows `Workflow`, which is a [supported workload type](../workloads-in-nvidia-run-ai/workload-types/supported-workload-types.md) registered with [Karta](../workloads-in-nvidia-run-ai/workload-types/extending-workload-support/README.md). This is why a workflow:

* Is listed in the [Workloads](../workloads-in-nvidia-run-ai/workloads.md) list with the type `Workflow`.
* Takes the defaults of that workload type: the `Deploy` category, `very-high` priority, and `non-preemptible`. You can set these values when you submit the workflow. See [Workflows](workflows.md#default-values).

Each task attempt is listed as a separate workload with the type `Task`. You cannot submit or register this type. It represents the pod of a task, so that the task has its own status and logs, and it takes the category, priority, and preemptibility of the workflow.

## Workflow Lifecycle

1. **Submit** - You submit the workflow, with its groups, dependencies, and profiles, into a project. See [Workflows](workflows.md).
2. **Validate** - NVIDIA Run:ai validates the structure of the workflow (names, dependency cycles, and references). A request that is not valid is rejected with an error that names the group and task.
3. **Compose** - NVIDIA Run:ai translates the workflow into an Argo Workflow and creates the supporting resources, such as a pod group for each group of tasks.
4. **Execute** - Groups run when their dependencies succeed. Independent groups run in parallel, and the tasks of a group are scheduled together.
5. **Monitor** - The workflow and each task are listed in the Workloads list with their status. The workflow progress shows the status of each group, attempt, and task, including the groups that did not start yet.
6. **Cancel** - You can cancel a running workflow. NVIDIA Run:ai terminates its tasks and keeps the workflow and its history in the Workloads list.
7. **Clean up** - Deleting a workflow removes the Argo Workflow and the resources that NVIDIA Run:ai created for it.
