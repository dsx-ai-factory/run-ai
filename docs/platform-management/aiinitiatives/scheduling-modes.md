# Scheduling Modes

A scheduling mode determines how the NVIDIA Run:ai Scheduler allocates resources among departments and projects within a [node pool](resources/node-pools.md).

You can configure a different scheduling mode for each node pool to meet the resource allocation requirements of different workloads, such as training, prototyping, and production inference. Each mode defines which scheduling capabilities are available, including guaranteed GPU quotas, ranks, weights, CPU quotas, and maximum GPU allocations.

NVIDIA Run:ai supports three scheduling modes:

* **Proportional** - The Scheduler distributes GPU resources based on the relative weight of each department and project.
* **Ranked** - The Scheduler allocates GPU resources to higher-ranked departments and projects first, then distributes the remaining resources in rank order.
* **Guaranteed quota** - Each department and project is entitled to a specified GPU quota. The Scheduler redistributes unused resources based on rank and weight.

## Choosing a Scheduling Mode

| Mode | Choose it when | Example use cases |
|---|---|---|
| **Proportional** | You want to divide a node pool by proportion, with no precedence between departments and projects. | Preemptible training on a shared node pool, where teams receive fixed shares, such as 2:1:1. A node pool that is split between teams by agreed percentages. |
| **Ranked** | Some departments or projects take precedence over others, and you do not want to reserve resources for any of them. | A shared research node pool where a priority team is served first. A training node pool where production-related projects come before exploratory ones. |
| **Guaranteed quota** | Each department and project needs a deserved amount of GPUs, and you want the Scheduler to share what is unused. | Production inference. A node pool that a team owns or pays for. Workspaces and other workloads that cannot be preempted. |

## Scheduling Capabilities by Mode

Each scheduling mode defines which scheduling capabilities are enabled for a node pool. The table below lists the state of each capability in each mode, using the following values:

* **On** or **Off** - The mode enables or disables the capability. You cannot change this state.
* **Optional** - The capability is disabled by default. You can enable it when you configure the node pool.
* **Unlimited by default** - The capability is a cap that is off by default, so there is no limit. You can turn it on when you configure the node pool.
* **Automatic or Custom** - The capability is always enabled. You choose whether the weight is calculated from **Guaranteed GPUs** or set manually.

For more details, refer to [Node Pools](resources/node-pools.md). The department and project forms show only the inputs that the mode of each node pool supports.

| Capability | Proportional | Ranked | Guaranteed quota |
|---|---|---|---|
| Guaranteed GPUs | Off | Off | On |
| Rank | Off | On | On |
| Weight within rank | On | On | Automatic or Custom |
| CPU quota | Off | Off | Optional |
| Max GPU allocation | Unlimited by default | Unlimited by default | Unlimited by default |

## How Resources Are Divided

The Scheduler divides a node pool's GPUs with the same calculation in every mode. The mode changes only the inputs to that calculation. The result for each department and project is its [fairshare](../runai-scheduler/scheduling/concepts-and-principles.md#fairshare-and-fairshare-balancing), the amount of resources that the Scheduler aims to give it.

The Scheduler calculates the fairshare in two steps:

1. **Deserved quota** - Each department and project receives its [deserved quota](../runai-scheduler/scheduling/concepts-and-principles.md#quota), up to the amount that its workloads request. The node pool form flags a total quota that exceeds the node pool's capacity. If the total quota exceeds the capacity anyway, the Scheduler still gives each department and project its full quota in this step, and it may not find resources for every workload that is within its quota. For more details, refer to [Over-subscription](../runai-scheduler/scheduling/concepts-and-principles.md#over-subscription).
2. **Over-quota resources** - The Scheduler divides the remaining GPUs as [over-quota resources](../runai-scheduler/scheduling/concepts-and-principles.md#over-quota). It starts with the highest [rank](../runai-scheduler/scheduling/concepts-and-principles.md#project-and-department-rank). Within a rank, it divides the GPUs in proportion to the [over-quota weight](../runai-scheduler/scheduling/concepts-and-principles.md#over-quota-weight) of each department and project. When a department or project requests less than its share, the Scheduler gives the difference to the others in the same rank. GPUs that a rank does not use move to the next rank.

In both steps, a department or project never receives more than its workloads request or more than its [Max GPU allocation](../runai-scheduler/scheduling/concepts-and-principles.md#max-gpu-device-allocation).

The Scheduler applies these steps on two levels, as described in [Multi-level quota system](../runai-scheduler/scheduling/concepts-and-principles.md#multi-level-quota-system). It first divides the node pool between departments. It then divides the share of each department between its projects. The request of a department is the sum of the requests of its projects.

The following table describes how each capability changes the calculation:

| Capability | When on | When off |
|---|---|---|
| Guaranteed GPUs | Each department and project receives its Guaranteed GPUs, its deserved quota, in step 1. | The deserved quota is 0, so the Scheduler divides all GPUs in step 2. |
| Rank | Step 2 serves higher ranks first. | All departments and projects share one rank. |
| Weight within rank | You set the over-quota weight of each department and project. | The weight equals the deserved quota. A department or project with a quota of 0 gets the minimum weight of 0.01. |
| Max GPU allocation | Each department and project receives no more than its Max GPU allocation. | No cap is applied. |

## How Each Mode Works

### Proportional

There is no deserved quota and no rank, so the Scheduler divides all GPUs in step 2 by weight alone. The weight of a department or project is shown as a percentage of the total weight. For example, a project with a weight of 2, where the weights total 20, receives 10% of the resources when every project requests at least its share.

Choose this mode when you want to divide a node pool between departments and projects by proportion, with no precedence between them.

### Ranked

There is no deserved quota, so the Scheduler divides all GPUs in step 2. Higher ranks are served first, and GPUs that a rank does not use move to the next rank. Within a rank, the Scheduler divides the GPUs by weight.

A rank is relative to its siblings in the same node pool. A project's rank is relative to the other projects in its department, and a department's rank is relative to the other departments.

Choose this mode when some departments or projects have precedence over others, and you do not want to reserve resources for any of them.

<Warning>

**Warning**

In **Ranked** and **Proportional** node pools, no department or project has a deserved GPU quota. A non-preemptible workload requires guaranteed quota, so a non-preemptible GPU workload in these node pools remains pending. Workspaces and all inference workloads are non-preemptible by default, and training workloads are preemptible by default. To run a workload in these node pools, set it as preemptible, or select a node pool that uses **Guaranteed quota**.

[Scheduler team to confirm: that a non-preemptible GPU workload never schedules in Ranked and Proportional node pools, and that a non-preemptible CPU-only workload can still be scheduled. Remove this line after confirmation.]

</Warning>

### Guaranteed Quota

The Scheduler runs both steps. Each department and project first receives its deserved quota. The Scheduler then divides the unused GPUs by rank and, within each rank, by weight. By default, the weight equals the quota, so the over-quota resources follow the same proportions as the quota. To set a custom weight, select **Custom** for **Weight within rank** when you configure the node pool.

Choose this mode when departments and projects need a deserved amount of GPUs, such as in a production or a team-owned node pool.

## Effect on Departments and Projects

The mode is set on the node pool, but it determines what each department and project can configure in that node pool. The department and project forms show only the inputs that the mode supports.

| Mode | Each department and project sets |
|---|---|
| **Proportional** | Weight. Max GPU allocation is unlimited unless you turn it on for the node pool. |
| **Ranked** | Rank. Weight within rank. Max GPU allocation is unlimited unless you turn it on for the node pool. |
| **Guaranteed quota** | Guaranteed GPUs and rank. The weight is calculated from Guaranteed GPUs by default, or set manually when you select **Custom** for **Weight within rank**. Max GPU allocation is unlimited unless you turn it on for the node pool. CPU quota is available when you turn it on for the node pool. |

## Simulating the Division

Before you save a node pool, you can preview how it would divide its GPUs between departments. The preview uses the Scheduler's [fairshare](../runai-scheduler/scheduling/concepts-and-principles.md#fairshare-and-fairshare-balancing) calculation, as described in [How Resources Are Divided](#how-resources-are-divided), and it reflects the values that you entered, including unsaved changes. Use it to see the effect of a change before it applies to real workloads.

The simulation assumes a demand for each department, which is the number of GPUs that the department's workloads would request. Given that demand, the result for each department shows three parts:

* **Guaranteed** - The GPUs that the department receives first, up to its deserved quota. Shown only in **Guaranteed quota** mode.
* **Over-quota** - The GPUs that the department receives from the remaining capacity, according to its rank and weight.
* **Unmet demand** - The part of the demand that the department does not receive.

Change a rank, a weight, a guaranteed amount, or a maximum, and the result updates, so you can compare how each setting shifts GPUs between departments. For the steps and the values that you can read for each department, refer to [Node Pools](resources/node-pools.md#simulating-workload-demand).

<Note>

**Note**

The simulation shows the fairshare, which is the Scheduler's target. Actual allocation can differ, for example, because GPUs are allocated as whole devices, workloads are scheduled as gangs, and reclaiming resources takes time. The simulation does not include [time-based fairshare](../runai-scheduler/scheduling/concepts-and-principles.md#time-based-fairshare).

</Note>

## Considerations

* Each node pool has its own scheduling mode. A department or project can therefore use different modes in different node pools.
* After you upgrade to 3.1, each existing node pool is assigned the scheduling mode that matches its configuration. A node pool with any quota becomes **Guaranteed quota**. A node pool with no quota and a non-default rank becomes **Ranked**. A node pool with no quota and custom weights becomes **Proportional**.
* After you save the node pool, you can only switch to a mode that offers additional capabilities, such as from **Proportional** to **Ranked** or from **Ranked** to **Guaranteed quota**. Once you select **Guaranteed quota** and save the node pool, you cannot change its scheduling mode.

## Next Steps

Now that you understand how scheduling modes work, manage the resources that they apply to:

* [Node Pools](resources/node-pools.md) - Create and manage the node pools that define the scheduling mode.
* [Departments](organization/departments.md) - Manage departments and their resources in each node pool.
* [Projects](organization/projects.md) - Manage projects and their resources in each node pool.
