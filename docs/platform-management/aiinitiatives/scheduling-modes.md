# Scheduling Modes

A scheduling mode defines how a node pool divides its resources between departments and projects. Each mode is a predefined combination of scheduling capabilities: whether the node pool uses **Guaranteed GPUs**, **Rank**, **Weight within rank**, **CPU quota**, and **Max GPU allocation**. You set the mode on the node pool because a node pool usually represents one use case, such as training, prototyping, or production inference, and each use case has its own resource management needs. For more details, refer to [Node Pools](resources/node-pools.md).

NVIDIA Run:ai provides three scheduling modes:

* **Proportional** - The Scheduler distributes GPU resources in proportion to the weight of each department and project.
* **Ranked** - Higher-ranked departments and projects receive GPU resources first. Remaining capacity goes to lower-ranked ones, in rank order.
* **Guaranteed quota** - Each department and project has a deserved GPU quota. The Scheduler redistributes unused quota by rank and weight.

## Choosing a Scheduling Mode

| Mode | Choose it when | Example use cases |
|---|---|---|
| **Proportional** | You want to divide a node pool by proportion, with no precedence between departments and projects. | Preemptible training on a shared node pool, where teams receive fixed shares, such as 2:1:1. A node pool that is split between teams by agreed percentages. |
| **Ranked** | Some departments or projects take precedence over others, and you do not want to reserve resources for any of them. | A shared research node pool where a priority team is served first. A training node pool where production-related projects come before exploratory ones. |
| **Guaranteed quota** | Each department and project needs a deserved amount of GPUs, and you want the Scheduler to share what is unused. | Production inference. A node pool that a team owns or pays for. Workspaces and other workloads that cannot be preempted. |

## Scheduling Capabilities by Mode

Each mode turns a set of capabilities on or off for the node pool. The mode fixes **Guaranteed GPUs** and **Rank**. For the other capabilities, the mode determines whether they are available, and you adjust them in the node pool's [advanced settings](#advanced-settings). The department and project forms show only the inputs that the mode of each node pool supports.

| Capability | Proportional | Ranked | Guaranteed quota |
|---|---|---|---|
| Guaranteed GPUs | Off | Off | On |
| Rank | Off | On | On |
| Weight within rank | On | Optional | Optional |
| CPU quota | Off | Off | Optional |
| Max GPU allocation | Off | Optional | Optional |

<Note>

**Note**

**CPU quota** is available only when **Guaranteed GPUs** is on. When **Guaranteed GPUs** is off, **Max GPU allocation** applies to GPUs only. In **Proportional** node pools there is no rank, so the weight field is named **Weight**.

</Note>

[Engineering/Product to confirm: (1) the Optional value of **Weight within rank** in **Ranked** node pools, and where it is set, because the advanced settings show **Weight within rank** only in **Guaranteed quota** node pools; (2) the Off value of **Max GPU allocation** in **Proportional** node pools, because the advanced settings show the **Max GPU allocation** toggle in every mode. Remove this line after confirmation.]

## Advanced Settings

The **Scheduling mode** step of the node pool form has an **Advanced settings** panel. To open it, click **ADVANCED SETTINGS**. The following settings are scheduling capabilities:

* **Weight within rank** - Available in **Guaranteed quota** node pools. Select **Automatic** to give each department and project a share of the unused resources in proportion to its quota. Select **Custom** to set the share of each department and project.
* **Max GPU allocation** - Turn on to set a Max GPU allocation for each department and project. When you turn it off, the Max GPU allocation of all departments in the node pool is reset to **Unlimited**.
* **CPU quota** - Available in **Guaranteed quota** node pools. Turn on to set CPU resources for each department and project. When you turn it off, the CPU compute and CPU memory quotas of departments and projects in the node pool are removed, their limit is set to **Auto**, and running workloads are not affected.

The panel also has settings that are not tied to the mode, such as **Time-based fairshare** and **Minimum guaranteed runtime**. For more details, refer to [Node Pools](resources/node-pools.md).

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
| Weight within rank | You set the over-quota weight of each department and project. | The weight equals the deserved quota. A department or project with a quota of 0 gets the minimum weight of 0.01. When Guaranteed GPUs is also off, all weights are equal. |
| Max GPU allocation | Each department and project receives no more than its Max GPU allocation. | No cap is applied. |

In the **Scheduling mode** step of the node pool form, the columns of the department table are numbered in the order in which the Scheduler applies them: **Guaranteed GPUs** (step 1), then **Rank** and **Weight within rank** (step 2), and **Max GPU allocation**, which limits both steps. The table shows only the capabilities that the mode of the node pool uses, so the numbers differ between modes. For example, in a **Ranked** node pool, **Rank** is column 1.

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

[Engineering/Product to confirm: that a non-preemptible GPU workload never schedules in Ranked and Proportional node pools, and the behavior of non-preemptible CPU-only workloads. Remove this line after confirmation.]

</Warning>

### Guaranteed Quota

The Scheduler runs both steps. Each department and project first receives its deserved quota. The Scheduler then divides the unused GPUs by rank and, within each rank, by weight. By default, the weight equals the quota, so the over-quota resources follow the same proportions as the quota. To set a custom weight, select **Custom** for **Weight within rank** in the node pool's [advanced settings](#advanced-settings).

Choose this mode when departments and projects need a deserved amount of GPUs, such as in a production or a team-owned node pool.

## Effect on Departments and Projects

The mode is set on the node pool, but it determines what each department and project can configure in that node pool. The department and project forms show only the inputs that the mode supports.

| Mode | Each department and project sets |
|---|---|
| **Proportional** | Weight. |
| **Ranked** | Rank. Weight within rank, as noted in the confirmation above. Max GPU allocation is available when you turn it on in the advanced settings. |
| **Guaranteed quota** | Guaranteed GPUs and rank. The weight is calculated from Guaranteed GPUs by default, or set manually when you select **Custom** for **Weight within rank**. Max GPU allocation and CPU quota are available when you turn them on in the advanced settings. |

Because each node pool has its own mode, the same department or project can have Guaranteed GPUs in one node pool and only a weight in another.

## Simulating the Division

In the **Scheduling mode** step of the node pool form, you can preview how the node pool's GPUs would be divided between departments before you save. The preview uses the Scheduler's [fairshare](../runai-scheduler/scheduling/concepts-and-principles.md#fairshare-and-fairshare-balancing) calculation, as described in [How Resources Are Divided](#how-resources-are-divided), with the values that you entered, including unsaved changes.

To preview the division, turn on **Simulate workload demand** in the **Result** column. Hover over the result bar of a department to see its **Expected guaranteed GPU allocation** and **Expected over-quota GPU allocation**, which are the GPUs that it would receive within its quota and over quota, its **Unmet GPU demand**, and the **Simulated real-time GPU demand**. In **Proportional** and **Ranked** node pools, which have no quota, the result is a single **Expected GPU allocation**. To see how the division changes, drag the demand of a department. By default, the simulation assumes that each department requests half of the node pool's GPUs, capped by its Max GPU allocation.

<Note>

**Note**

The simulation shows the fairshare, which is the Scheduler's target. Actual allocation can differ, for example, because GPUs are allocated as whole devices, workloads are scheduled as gangs, and reclaiming resources takes time.

</Note>

## Considerations

* Each node pool has its own scheduling mode. A department or project can therefore use different modes in different node pools.
* **Guaranteed GPUs** is not available on a node pool that uses **Ranked** or **Proportional**. After you save a node pool, its scheduling mode cannot be changed.

## Next Steps

Now that you understand how scheduling modes work, manage the resources that they apply to:

* [Node Pools](resources/node-pools.md) - Create and manage the node pools that define the scheduling mode.
* [Departments](organization/departments.md) - Manage departments and their resources in each node pool.
* [Projects](organization/projects.md) - Manage projects and their resources in each node pool.
