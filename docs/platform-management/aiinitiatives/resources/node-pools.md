# Node Pools

Node pools assist in managing heterogeneous resources effectively. A node pool is a NVIDIA Run:ai construct representing a set of nodes grouped into a bucket of resources using a predefined node label (e.g. NVIDIA GPU type) or an administrator-defined node label (any key/value pair).

Typically, the grouped nodes share a common feature or property, such as GPU type or other HW capability (such as Infiniband connectivity), or represent a proximity group (i.e. nodes interconnected via a local ultra-fast switch). Researchers and ML Engineers would typically use node pools to run specific workloads on specific resource types.

In the NVIDIA Run:ai Platform a user with the System administrator role can create, view, edit, and delete node pools. Creating a new node pool creates a new instance of the NVIDIA Run:ai [Scheduler](../../runai-scheduler/scheduling/how-the-scheduler-works.md). Workloads submitted to a node pool are scheduled using the node pool’s designated scheduler instance.

Once created, the new node pool is automatically assigned to all [projects](../../aiinitiatives/organization/projects.md) and [departments](../../aiinitiatives/organization/departments.md), so any project can submit workloads to it. The resources that each project and department receives depend on the scheduling mode of the node pool. For more information, see [Scheduling Modes](../scheduling-modes.md).

When submitting a new [workload](../../../workloads-in-nvidia-run-ai/workloads.md), users can add a prioritized list of node pools. The node pool selector picks one node pool at a time (according to the prioritized list) and the designated node pool scheduler instance handles the submission request and tries to match the requested resources within that node pool. If the scheduler cannot find resources to satisfy the submitted workload, the node pool selector moves the request to the next node pool in the prioritized list, if no node pool satisfies the request, the node pool selector starts from the first node pool again until one of the node pools satisfies the request.

## Node Pools Table

The Node pools table can be found under **Resources** in the NVIDIA Run:ai platform.

The Node pools table lists all the node pools defined in the NVIDIA Run:ai platform and allows you to manage them.

<Note>

**Note**

By default, the NVIDIA Run:ai platform includes a single node pool named ‘default’. When no other node pool is defined, all existing and new nodes are associated with the ‘default’ node pool. When deleting a node pool, if no other node pool matches any of the nodes’ labels, the node will be included in the default node pool.

</Note>

<figure><img src="../../../assets/nodepools-new.png" alt=""/><figcaption></figcaption></figure>

The Node pools table consists of the following columns:

| Column                          | Description                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| ------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Node pool                       | The node pool name, set by the administrator during its creation (the node pool name cannot be changed after its creation).                                                                                                                                                                                                                                                                                                                                                                         |
| Status                          | <p>Node pool status: Creating, Updating, Empty, Ready, Unschedulable, Missing Prerequisites, Deleting, Deleted:</p><ul><li>Empty - No nodes are currently included in that node pool.</li><li>Ready - The Scheduler can use this node pool to schedule workloads.</li><li>Unschedulable - The Scheduler cannot use this node pool to schedule workloads.</li><li>Missing Prerequisites - The node pool has [NUMA-aware scheduling](numa-aware-scheduling.md) enabled, and one or more of its nodes are missing a prerequisite for it: the node's NodeResourceTopology data is missing or invalid, or its Topology Manager policy is set to `none`.</li></ul><p>The status also includes a status message that provides more details.</p>                                                                             |
| Cluster                         | The cluster that the node pool belongs to. The column is shown only when more than one cluster is available.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| <p>Label key<br/>Label value</p> | The node pool controller will use this node-label key-value pair to match nodes into this node pool.                                                                                                                                                                                                                                                                                                                                                                                                |
| Node(s)                         | List of nodes included in this node pool. Click the field to view details (the details are in the [Nodes](nodes.md) article). The column is shown only when you have permission to view nodes. |
| Network topology                | The network topology associated with this node pool                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| MNNVL                           | Indicates whether the discovery method of Multi-Node NVL nodes is done automatically or manually                                                                                                                                                                                                                                                                                                                                                                                                    |
| MNNVL label key                 | The label key that is used to automatically detect if a node is part of an MNNVL domain. The default MNNVL domain label is `nvidia.com/gpu.clique`.                                                                                                                                                                                                                                                                                                                                                 |
| MNNVL nodes                     | Indicates whether MNNVL nodes are detected - automatically or manually.                                                                                                                                                                                                                                                                                                                                                                                                                             |
| Minimum guaranteed runtime      | The minimum guaranteed runtime that a workload will run before it can be preempted by a higher priority workload.                                                                                                                                                                                                                                                                                                                                                                                   |
| GPU node placement strategy     | Sets the Scheduler node-level strategy for the assignment of pods requesting **both GPU and CPU resources** to nodes, which can be either Bin-pack or Spread. By default, Bin-Pack is used, but can be changed to Spread by editing the node pool. When set to Bin-pack the scheduler will try to fill nodes as much as possible before using empty or sparse nodes, when set to spread the scheduler will try to keep nodes as sparse as possible by spreading workloads across as many nodes as it succeeds. |
| GPU device placement strategy   | Sets the Scheduler device-level strategy for the assignment of pods requesting **both GPU and CPU resources** to GPU devices within a node, which can be either Bin-pack or Spread. By default, Bin-Pack is used, but can be changed to Spread by editing the node pool. When set to Bin-pack the scheduler will try to place as many workloads as possible on each GPU device to minimize the number of GPU devices used, when set to Spread the scheduler will try to spread workloads across GPU devices within each node to maximize the available resources per workload. |
| CPU node placement strategy     | Sets the Scheduler node-level strategy for the assignment of pods requesting **only CPU** **resources** to nodes, which can be either Bin-pack or Spread. By default, Bin-Pack is used, but can be changed to Spread by editing the node pool. When set to Bin-pack the scheduler will try to fill nodes as much as possible before using empty or sparse nodes, when set to spread the scheduler will try to keep nodes as sparse as possible by spreading workloads across as many nodes as it succeeds.     |
| Total GPU devices               | The total number of GPU devices installed into nodes included in this node pool. For example, a node pool that includes 12 nodes each with 8 GPU devices would show a total number of 96 GPU devices.                                                                                                                                                                                                                                                                                               |
| Total GPU memory                | The total amount of GPU memory included in this node pool. The total amount of GPU memory installed in nodes included in this node pool. For example, a node pool that includes 12 nodes, each with 8 GPU devices, and each device with 80 GB of memory would show a total memory amount of 7.68 TB.                                                                                                                                                                                                |
| Allocated GPUs                  | The total allocation of GPU devices in units of GPUs (decimal number). For example, if 3 GPUs are 50% allocated, the field prints out the value 1.50. This value represents the portion of GPU memory consumed by all running pods using this node pool. ‘Allocated GPUs’ can be larger than ‘Projects’ GPU quota’ if over quota is used by workloads, but not larger than GPU devices.                                                                                                             |
| Total CPU (Cores)               | The number of CPU cores installed on nodes included in this node                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| Total CPU memory                | The total amount of CPU memory installed on nodes using this node pool                                                                                                                                                                                                                                                                                                                                                                                                                              |
| Allocated CPU (Cores)           | The total allocation of CPU compute in units of Cores (decimal number). This value represents the amount of CPU cores consumed by all running pods using this node pool. ‘Allocated CPUs’ can be larger than ‘Projects’ GPU quota’ if over quota is used by workloads, but not larger than CPUs (Cores).                                                                                                                                                                                            |
| Allocated CPU memory            | The total allocation of CPU memory in units of TB/GB/MB (decimal number). This value represents the amount of CPU memory consumed by all running pods using this node pool. ‘Allocated CPUs’ can be larger than ‘Projects’ CPU memory quota’ if over quota is used by workloads, but not larger than CPU memory.                                                                                                                                                                                    |
| Last updated                    | The date and time when the node pool was last updated                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| Creation time                   | The date and time when the node pool was created                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| Workload(s)                     | List of workloads running on nodes included in this node pool, click the field to view details (described below in this article)                                                                                                                                                                                                                                                                                                                                                                    |

### Workloads Associated with the Node Pool

Click one of the values in the Workload(s) column, to view the list of workloads and their parameters.

<Note>

**Note**

This column is only viewable if your role in the NVIDIA Run:ai platform gives you read access to workloads, even if you are allowed to view workloads, you can only view the workloads within your allowed scope. This means, there might be more pods running on this node than appear in the list your are viewing.

</Note>

| Column                        | Description                                                                                                                                                                                |
| ----------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Workload                      | The name of the workload. If the workloads’ type is one of the recognized types (for example: Pytorch, MPI, Jupyter, Ray, Spark, Kubeflow, and many more), an appropriate icon is printed. |
| Type                          | The NVIDIA Run:ai platform type of the workload - Workspace, Training, or Inference                                                                                                        |
| Status                        | The state of the workload. The Workloads state is described in the NVIDIA Run:ai [workloads](../../../workloads-in-nvidia-run-ai/workloads.md) section                                     |
| Created by                    | The user or service account created this workload                                                                                                                                          |
| Running/requested pods        | The number of running pods out of the number of requested pods within this workload.                                                                                                       |
| Creation time                 | The workload’s creation date and time                                                                                                                                                      |
| Allocated GPU compute         | The total amount of GPU compute allocated by this workload. A workload with 3 Pods, each allocating 0.5 GPU, will show a value of 1.5 GPUs for the workload.                               |
| Allocated GPU memory          | The total amount of GPU memory allocated by this workload. A workload with 3 Pods, each allocating 20GB, will show a value of 60 GB for the workload.                                      |
| Allocated CPU compute (cores) | The total amount of CPU compute allocated by this workload. A workload with 3 Pods, each allocating 0.5 Core, will show a value of 1.5 Cores for the workload.                             |
| Allocated CPU memory          | The total amount of CPU memory allocated by this workload. A workload with 3 Pods, each allocating 5 GB of CPU memory, will show a value of 15 GB of CPU memory for the workload.          |

### Customizing the Table View

* Filter - Click ADD FILTER, select the column to filter by, and enter the filter values
* Search - Click SEARCH and type the value to search by
* Sort - Click each column header to sort by
* Column selection - Click COLUMNS and select the columns to display in the table
* Download table - Click MORE and then Click Download as CSV. Export to CSV is limited to 20,000 rows.
* Show/Hide details - Click to view additional information on the selected row

### Show/Hide Details

Select a row in the Node pools table and then click Show details in the upper-right corner of the action bar. The details window appears, presenting metrics graphs for the whole node pool:

* **Node GPU allocation** - This graph shows an overall sum of the Allocated, Unallocated, and Total number of GPUs for this node pool, over time. From observing this graph, you can learn about the occupancy of GPUs in this node pool, over time.
* **GPU Utilization Distribution** - This graph shows the distribution of GPU utilization in this node pool over time. Observing this graph, you can learn how many GPUs are utilized up to 25%, 25%-50%, 50%-75%, and 75%-100%. This information helps to understand how many available resources you have in this node pool, and how well those resources are utilized by comparing the allocation graph to the utilization graphs, over time.
* **GPU Utilization** - This graph shows the average GPU utilization in this node pool over time. Comparing this graph with the GPU Utilization Distribution helps to understand the actual distribution of GPU occupancy over time.
* **GPU Memory Utilization** - This graph shows the average GPU memory utilization in this node pool over time, for example an average of all nodes’ GPU memory utilization over time.
* **CPU Utilization** - This graph shows the average CPU utilization in this node pool over time, for example, an average of all nodes’ CPU utilization over time.
* **CPU Memory Utilization** - This graph shows the average CPU memory utilization in this node pool over time, for example an average of all nodes’ CPU memory utilization over time.

## Adding a New Node Pool

You create a node pool in three steps: **Cluster & name**, **Scheduling mode**, and **Topology & placement**. The first step creates the node pool. Each of the next steps saves its own settings. To move between steps, use the list of steps on the left side of the form.

To create a new node pool:

1. Click **+NEW NODE POOL**
2. Select the **cluster** under which to create the node pool.
3. Enter a **name** for the node pool. The name must start with a lowercase letter and can contain only lowercase Latin letters, numbers, and a hyphen ('-'). The name cannot end with a hyphen. The name can have up to 40 characters.
4. Optionally, enter a **description** of up to 250 characters.
5. Set the **label** for the nodes that belong to this node pool. The node pool controller uses this node label key-value pair to match nodes into this node pool.
   * **Key** - The unique identifier of a node label. Select a key from the list, or type a new one. The list shows the label keys found on the nodes of the selected cluster.
     * The key must fit the following regular expression: `^(([A-Za-z0-9][-A-Za-z0-9_.]*)?[A-Za-z0-9])?/?([A-Za-z0-9][-A-Za-z0-9_.]*)?[A-Za-z0-9]$`
     * The administrator can put an automatically preset label such as the nvidia.com/gpu.product that labels the GPU type or any other key from a node label.
   * **Value** - The value of that label identifier (key). The **Value** field appears after you set the key. Select a value from the list, or type a new one. The list shows the values of that key found on the nodes of the selected cluster. The same key may have different values. In this case, they are considered as different labels.
     * The value must fit the following regular expression: `^(([A-Za-z0-9][-A-Za-z0-9_.]*)?[A-Za-z0-9])?$`
     * A value that another node pool already uses with the same key cannot be selected or entered.
   * A node pool is defined by a single key-value pair. You must not use different labels that are set on the same node by different node pools. This situation may lead to unexpected results.
6. Choose how to proceed:
   * Click **CREATE NODE POOL & CLOSE** to create the node pool and return to the Node pools table.
   * Click **CREATE NODE POOL & CONTINUE** to create the node pool and set the scheduling mode.

    <Note>

    **Note**

    When you select **CREATE NODE POOL & CLOSE**, the node pool is created without further settings. The following defaults are applied:

    * The scheduling mode is **Proportional**. Departments have no guaranteed quota and no rank, so the Scheduler divides the node pool's GPUs between departments according to their weights. For more information, see [Scheduling Modes](../scheduling-modes.md).
    * The node pool is assigned to all projects and departments with a quota of zero GPU resources, no limit on the maximum GPU allocation, unlimited CPU resources, and a weight of 2.
    * MNNVL is set to **Auto-detect**.
    * GPU node placement, GPU device placement, and CPU node placement use **Bin-pack**.
    * NUMA-aware scheduling is off.

    </Note>

### Setting the Scheduling Mode

In the **Scheduling mode** step, select how the Scheduler distributes the node pool's GPUs among departments. Choose **Proportional**, **Ranked**, or **Guaranteed quota**. After you save the node pool, you can switch to a mode that offers additional capabilities, such as from **Proportional** to **Ranked** or from **Ranked** to **Guaranteed quota**. You can also switch from **Ranked** back to **Proportional** if no department or project has a non-default rank. Once you select **Guaranteed quota** and save the node pool, you cannot change its scheduling mode in the UI. To move an existing node pool to **Ranked** or **Proportional**, use the [API steps](#switching-an-existing-node-pool-to-ranked-or-proportional-api).

For each mode, the order of its settings is the order in which the Scheduler considers resource allocation in real time. For more details about how the Scheduler divides the GPUs, see [How Resources Are Divided](../scheduling-modes.md#how-resources-are-divided).

| Mode | Settings, in order |
|---|---|
| **Proportional** | Weight, Max GPU allocation |
| **Ranked** | Rank, Weight within rank, Max GPU allocation |
| **Guaranteed quota** | Guaranteed GPUs, Rank, Weight within rank, Max GPU allocation |

In every mode, you can also:

* Click **Add filter** to filter the departments by name, and click **APPLY**. In **Ranked** and **Guaranteed quota** modes, you can also filter by rank.
* Click **SEARCH** to find a department.
* Turn on **Simulate workload demand** to preview how the GPUs would be divided. For more details, see [Simulating Workload Demand](#simulating-workload-demand).
* Click **ADVANCED SETTINGS** to set additional scheduling settings for the node pool. For more details, see [Advanced Settings](#advanced-settings).
* Click **+NEW DEPARTMENT** to create a department without leaving the form. Enter a name, an optional description, and the department administrators, and then click **CREATE DEPARTMENT**. The department is created under the node pool's cluster, so it is available in all of the cluster's node pools. It is created immediately, even if you do not save this step.
* Click **RESET** to discard your unsaved changes.

#### Proportional Mode

This scheduling mode distributes GPU resources proportionally according to each department's weight. Departments have no guaranteed quota and no rank, so the share of a department depends only on its weight relative to the weights of the other departments. Use it when you want to divide the node pool by proportion, with no precedence between departments.

While you set the following, you can turn on **Simulate workload demand** to preview how the GPUs would be divided. For more details, see [Simulating Workload Demand](#simulating-workload-demand).

1. Set the **Weight** of each department. The weight determines each department's proportional share of the GPUs in the node pool, shown as a percentage of the total weight. For example, a department with a weight of 2, where the weights total 20, receives 10% of the GPUs when every department requests at least its share. Enter a whole number from 0 to 20:
   * Click the **Weight** value of the department
   * Enter the new value
   * Click **APPLY**
2. Click **ADVANCED SETTINGS** to set additional scheduling settings for the node pool. For more details, see [Advanced Settings](#advanced-settings).
3. Click **SAVE & CONTINUE**

#### Ranked Mode

This scheduling mode gives higher-ranked departments GPU resources first. Remaining capacity goes to lower-ranked ones, in rank order, and departments in the same rank share the GPUs by weight. Departments have no guaranteed quota. Use it when some departments take precedence over others and you do not want to reserve GPUs for any of them.

While you set the following, you can turn on **Simulate workload demand** to preview how the GPUs would be divided. For more details, see [Simulating Workload Demand](#simulating-workload-demand).

1. Rank departments in the order in which their workloads will be scheduled. The highest rank receives over-quota capacity first. Unused capacity flows down to the next rank, where it is distributed proportionally by weight within the rank. The table groups departments by rank, and by default all departments are in the **Medium low** rank. Select departments to move them to another rank:
   * Select one or more departments
   * Click **MOVE TO RANK**
   * Select the **Destination rank**
   * Click **MOVE \<n> DEPARTMENTS** to confirm the change

   To learn more about ranks, see [The NVIDIA Run:ai Scheduler: concepts and principles](../../runai-scheduler/scheduling/concepts-and-principles.md#project-and-department-rank).
2. Set the **Weight within rank** of each department. The weight determines each department's proportional share of the over-quota resources within its rank. Unused capacity flows down to the next rank, where it is distributed by weight. The weight is shown as a percentage of the total weight in the rank. Enter a whole number from 0 to 20:
   * Click the **Weight within rank** value of the department
   * Enter the new value
   * Click **APPLY**
3. Click **ADVANCED SETTINGS** to set additional scheduling settings for the node pool. For more details, see [Advanced Settings](#advanced-settings).
4. Click **SAVE & CONTINUE**

#### Guaranteed Quota Mode

This scheduling mode gives each department a guaranteed GPU quota. Each department first receives its quota, up to the amount that its workloads request. Any unused quota is redistributed by rank and weight. Use it when departments need a deserved amount of GPUs, such as in a production or team-owned node pool.

While you set the following, you can turn on **Simulate workload demand** to preview how the GPUs would be divided. For more details, see [Simulating Workload Demand](#simulating-workload-demand).

1. Set the **Guaranteed GPUs** of each department. These GPUs are guaranteed to the department and allocated before any sharing whenever its workloads request them. Cluster conditions such as fragmentation can occasionally prevent the full quota from being allocated. Across all departments, quota should not exceed the node pool's capacity:
   * Click the **Guaranteed GPUs** value of the department
   * Enter the new value
   * Click **APPLY**

   <Note>

   **Note**

   * You can assign departments a total quota above the node pool's capacity, but the node pool cannot guarantee all of it. Departments may not receive their full guaranteed quota.
   * You can set a department's quota below the total quota already assigned to its projects. When **Limit projects from exceeding department quota** is turned on in **General settings**, the quota of a department must be equal to or above the total quota of its projects.

   </Note>
2. Rank departments in the order in which their workloads will be scheduled. The highest rank receives over-quota capacity first. Unused capacity flows down to the next rank, where it is distributed proportionally by weight within the rank. Select departments to move them to another rank:
   * Select one or more departments
   * Click **MOVE TO RANK**
   * Select the **Destination rank**
   * Click **MOVE \<n> DEPARTMENTS** to confirm the change

   To learn more about ranks, see [The NVIDIA Run:ai Scheduler: concepts and principles](../../runai-scheduler/scheduling/concepts-and-principles.md#project-and-department-rank).
3. Set the **Weight within rank** of each department. The weight determines each department's proportional share of the over-quota resources within its rank. Unused capacity flows down to the next rank, where it is distributed by weight. With automatic weights, a department with 0 guaranteed GPUs gets the minimum weight. The weight is shown as a percentage of the total weight in the rank. By default, the weight is set automatically from the quota. To set it yourself:
   * Click **ADVANCED SETTINGS** and select **Custom** for [Weight within rank](#advanced-settings)
   * Click the **Weight within rank** value of the department
   * Enter the new value
   * Click **APPLY**
4. Click **ADVANCED SETTINGS** to set additional scheduling settings for the node pool. For more details, see [Advanced Settings](#advanced-settings).
5. Click **SAVE & CONTINUE**

#### Advanced Settings

Click **ADVANCED SETTINGS** to set the following. These settings apply to every scheduling mode, except where noted.

1. **Weight within rank** - Available in **Guaranteed quota** mode. Select how the weight of each department is set:
   * **Automatic** - A department gets a proportion of unused resources relative to its quota, and the weight cannot be modified. This is the default.
   * **Custom** - Set the proportion of unused resources a department can get on top of its quota. You set the weight of each department in the table.
2. **Max GPU allocation** - By default, the maximum is unlimited. You can limit the number of GPUs each department can use from this node pool. In **Guaranteed quota** mode, this is the maximum sum of quota and over-quota GPUs, and the maximum of a department must be equal to or above its **Guaranteed GPUs**. To set a limit:
   * Turn on **Max GPU allocation**
   * Click the **Max GPU allocation** value of the department
   * Enter the maximum number of GPUs
   * Click **APPLY**

   Clearing the value sets the maximum back to **Unlimited**.

   Turning the toggle off resets the maximum of all departments in the node pool to unlimited. Click **RESET & DISABLE** to confirm, or **KEEP ENABLED** to keep the limits.
3. **Time-based fairshare** - When enabled, the Scheduler adjusts fairshare scores based on each project’s weight and historical resource usage. Historical usage data is not persisted by default. When disabled, the Scheduler uses the default fairshare, where scheduling fairness is based on the project’s current weight and resource usage. For more details, see [Time-based fairshare](../../runai-scheduler/scheduling/concepts-and-principles.md#time-based-fairshare). To persist historical usage data across restarts, enable persistent data at the cluster level. For details, see [Advanced cluster configurations](../../../installation-and-configuration/configuration/cluster-config.md#time-based-fairshare).

   * **Historical usage weight** - Set the weight value that determines how a project's historical resource usage affects its fairshare. Default is 1. The weight determines how strongly historical resource usage influences fairshare scores:
     * **0** - History is ignored; fairshare is based on current weight only.
     * **0–1** - History has partial influence; lower values reduce its effect. Historical usage compensates for deficient usage or penalizes excess usage to a lesser degree.
     * **1** - History and current weight are balanced equally. If historical usage equals the current weight, the fairshare matches exactly the weight portion.
     * **>1** - History dominates; higher values amplify its effect.
   * **Historical usage window** - Set the duration of the historical usage window in **Days**, **Hours**, and **Minutes**. Default is 7 days. The duration defines the sliding window used to calculate historical resource usage. At any given moment, the system looks only at usage within this duration from the current time. As time passes, the window slides forward continuously, including new usage and dropping old usage that falls outside the window.

   Administrators can customize additional time-based fairshare configuration parameters at the node pool level using the [Node pools](api:main-api:GET/api/v1/node-pools) API.
4. **Minimum guaranteed runtime** - The minimum time a preemptible workload is guaranteed to run once it is scheduled in this node pool, before it can be preempted and its resources reallocated to other workloads. You can set the value in days, hours, minutes, and seconds. Default is 0.
5. **CPU quota** - Available in **Guaranteed quota** mode. When enabled, CPU resources can be set per department or project. For more details, see [Departments](../organization/departments.md) and [Projects](../organization/projects.md). When you turn it off, the CPU compute and CPU memory quotas of departments and projects in the node pool are removed, and their limit is set to Auto. Running workloads are not affected.

#### Simulating Workload Demand

Turn on **Simulate workload demand** in the **Result** column to preview how the GPUs would be divided. Hover over the result bar of a department to see:

* **Guaranteed GPU allocation** - The Guaranteed GPUs of the department. Shown in **Guaranteed quota** mode.
* **Weight within rank** - The weight of the department as a percentage of the total weight in its rank. In **Proportional** mode, the field is **Weight**.
* **Max GPU allocation** - The maximum number of GPUs that the department can use. Shown when the **Max GPU allocation** toggle is on.
* **Expected over-quota GPU allocation** - The GPUs that the department would receive above its quota. In **Proportional** and **Ranked** modes, this is **Expected GPU allocation**.
* **Unmet GPU demand** - The part of the simulated demand that the department would not receive.
* **Simulated real-time GPU demand** - The demand that the simulation uses for the department. By default, it is half of the GPUs of the node pool. To change it, drag the demand.

### Setting Topology and Placement

In the **Topology & placement** step, set the node pool's network topology and how workloads are placed on its nodes.

1. Select the **network topology** that represents this node pool’s network. This optimizes placement and accelerates distributed workloads by keeping pods on nodes that are as close to each other as possible in the network. Network topologies are defined at the cluster level and must be associated with one or more node pools. Administrators can create and manage network topologies from the [Clusters](../../../installation-and-configuration/operations/clusters.md#managing-network-topologies) page and attach them to node pools, or create a network topology directly while configuring a node pool.
   *   To add a topology that represents the node pool's network:

       * Click **+ NEW NETWORK TOPOLOGY**
       * Enter a unique **name** for the topology. If the name already exists, you will be requested to enter a different name.
       * Click **+ LABEL** to add the node label keys that represent the network hierarchy
         * Order labels from farthest (first) to closest (last)
         * Ensure the labels match the corresponding keys on the nodes. For example: `cloud.provider.com/topology-block`, `cloud.provider.com/topology-rack`, `kubernetes.io/hostname`
         * Drag labels to adjust their order if needed
       * Click **SAVE NETWORK TOPOLOGY**

       See [Accelerating workloads with network topology-aware scheduling](../../aiinitiatives/resources/topology-aware-scheduling/README.md) for more details.
2. Define whether MNNVL is present on this node pool. For more details, see [Using GB200 NVL72 and Multi-Node NVLink domains](../../aiinitiatives/resources/using-gb200.md):
   * **Auto-detect** - Automatically detect whether the node pool contains any MNNVL nodes. MNNVL nodes that share the same ID are part of the same NVL rack. This is the default.
   * **MNNVL is present** - Explicitly indicate that the node pool contains MNNVL nodes.
   * **MNNVL is not present** - Explicitly indicate that the node pool does not contain MNNVL nodes.
3. Optionally, set the node **label** that is used to detect MNNVL nodes. If you leave it empty, the default label `nvidia.com/gpu.clique` is used.
4. Set **NUMA-aware scheduling** - When enabled, the Scheduler places workloads so that GPU, CPU, and CPU memory are allocated within the same NUMA node where possible, minimizing cross-NUMA fragmentation and improving performance. There are cluster prerequisites for enabling this feature. When disabled, the Scheduler places workloads using aggregate node capacity only, without considering NUMA topology. See [Configuring NUMA-Aware Scheduling](../../../platform-management/aiinitiatives/resources/numa-aware-scheduling.md) for more details.
5. Expand **Placement strategy** to configure the following:
   * **GPU pods** - GPU workloads are workloads that request both GPU and CPU resources.
     * Set the **node placement strategy** - Determines how workloads are distributed across nodes in the node pool:
       * **Bin-pack** - Place as many workloads as possible in each GPU and node to use fewer resources and maximize GPU and node vacancy. This is the default.
       * **Spread** - Spread workloads across as many GPUs and nodes as possible to minimize the load and maximize the available resources per workload.
     * Set the **device placement strategy** - Determines how workloads are distributed across GPU devices within each node:
       * **Bin-pack** - Place as many workloads as possible on each GPU device to minimize the number of GPU devices used. This is the default.
       * **Spread** - Spread workloads across GPU devices within each node to maximize the available resources per workload.
   * **CPU pods** - CPU workloads are workloads that request purely CPU resources.
     * Set the **node placement strategy** - Determines how CPU workloads are distributed across nodes in the node pool:
       * **Bin-pack** - Place as many workloads as possible in each CPU and node to use fewer resources and maximize CPU and node vacancy. This is the default.
       * **Spread** - Spread workloads across as many CPUs and nodes as possible to minimize the load and maximize the available resources per workload.
6. Click **SAVE & CLOSE**

### Labeling Nodes for Node Pool Grouping

The administrator can use a preset node label, such as the `nvidia.com/gpu.product` that labels the GPU type, or configure any other node label (e.g. `faculty=physics`).

To assign a label to nodes you want to group into a node pool, set a node label on each node:

1.  Obtain the list of nodes and their current labels by copying the following to your terminal:

    ```bash
    kubectl get nodes --show-labels
    ```
2.  Annotate a specific node with a new label by copying the following to your terminal:

    ```bash
    kubectl label node <node-name> <key>=<value>
    ```

### Labeling Nodes via Cloud Providers

Most cloud providers allow you to configure node labels at the node pool level. You can apply labels when creating a cluster, creating a node pool, or by editing an existing node pool.

Ensure that each node is labeled using the Kubernetes label format. This label ensures that workloads are scheduled correctly based on node pool definitions:

```bash
run.ai/type=<TYPE_VALUE>
```

Refer to the provider-specific documentation below for guidance on how to configure node pool labels:

* [Google Kubernetes Engine (GKE)](https://cloud.google.com/kubernetes-engine/docs/concepts/kubernetes-engine-overview)
* [Azure Kubernetes Service (AKS)](https://learn.microsoft.com/en-us/azure/aks/)
* [Amazon Elastic Kubernetes (EKS)](https://docs.aws.amazon.com/eks/)

## Editing a Node Pool

1. Select the node pool you want to edit
2. Click **EDIT**
3. From the dropdown menu, select the form you want to modify: **Description**, **Scheduling mode**, or **Topology & placement**
4. Update the settings and click **SAVE & CLOSE**

<Note>

**Note**

When editing a node pool:

* You can navigate directly to a specific form without completing the full node pool creation flow again.
* Changes apply only to the selected form; previously configured settings in other forms remain unchanged.
* In the **Description** form, only the description can be changed. The cluster, name, and label cannot be modified after the node pool is created.
* After you save the node pool, you can switch to a mode that offers additional capabilities, such as from **Proportional** to **Ranked** or from **Ranked** to **Guaranteed quota**. You can also switch from **Ranked** back to **Proportional** if no department or project has a non-default rank. Once you select **Guaranteed quota** and save the node pool, you cannot change its scheduling mode in the UI. To move an existing node pool to **Ranked** or **Proportional**, use the [API steps](#switching-an-existing-node-pool-to-ranked-or-proportional-api).

</Note>

## Switching an Existing Node Pool to Ranked or Proportional (API)

In the UI, a node pool saved as **Guaranteed quota** cannot change its scheduling mode. To move it to **Ranked** or **Proportional**, use the API. The API requires that quotas, and for **Proportional** also ranks, are reset before they are turned off.

<Warning>

**Warning**

Switching the mode removes guaranteed GPU quota from every department and project in the node pool. Running non-preemptible workloads keep running. If one is rescheduled, it remains pending, because no quota guarantees its GPUs. Preemptible workloads can be reclaimed. Plan the switch for a time when you can accept this, and pause any script that sets quotas in this node pool.

</Warning>

Before you start:

* Record the current GPU quotas, GPU limits, ranks, and weights of the node pool. Also record the CPU and memory quotas of its departments and projects, because turning off CPU quota resets them. The reset removes the GPU quotas and ranks. GPU limits and custom weights are kept.
* You need permission to edit node pools, and permission to update departments and projects at the cluster scope or wider.

To switch the node pool:

1. If the node pool uses automatic weights, turn on adjustable weights first. Send [`PATCH /api/v1/node-pools/{nodepoolId}`](api:main-api:PATCH/api/v1/node-pools/{nodepoolId}) with `{"schedulingCapabilities": {"adjustableWeights": true}}`. This lets the Scheduler set the weights from the existing quotas before the next step clears them.
2. Reset the GPU quota of every project in the node pool, then of every department, including the default department. Send `POST /api/v1/org-unit/projects/resources/reset`, then `POST /api/v1/org-unit/departments/resources/reset`, each with `"action": "QUOTAS_TO_DEFAULT"`, the `clusterId`, and the node pool ID in `nodePoolIds`. Each request accepts up to five node pool IDs.
3. For **Proportional** only, reset the ranks in the same way, with `"action": "RANKS_TO_DEFAULT"`.
4. Turn off CPU quota on the node pool. Send `PATCH /api/v1/node-pools/{nodepoolId}` with `{"schedulingCapabilities": {"cpuQuota": false}}`. The Scheduler resets the CPU and memory quotas of departments and projects.
5. Switch the mode. Send `PATCH /api/v1/node-pools/{nodepoolId}` with the `schedulingCapabilities` of the new mode:

   | Mode | `quota` | `ranks` | `adjustableWeights` | `cpuQuota` | `limits` |
   | --- | --- | --- | --- | --- | --- |
   | **Ranked** | `false` | `true` | `true` | `false` | Keep the current value |
   | **Proportional** | `false` | `false` | `true` | `false` | Keep the current value |

6. Send `GET /api/v1/node-pools/{nodepoolId}` and check that `schedulingCapabilities` shows the new mode.

If a request is refused, it returns HTTP 400 with the departments and projects that still hold quota or ranks, and the reset action you need. Run that reset, then send the request again.

The reset cannot be undone. To go back to **Guaranteed quota**, send the same `PATCH` request with `quota` set to `true` and `ranks` set to `true`, then set the quotas and ranks again from the values you recorded.

## Deleting a Node Pool

1. Select the node pool you want to delete
2. Click **DELETE**
3. On the dialog, click **DELETE** to confirm the deletion

<Note>

**Note**

The default node pool cannot be deleted. When deleting a node pool, if no other node pool matches any of the nodes’ labels, the node will be included in the default node pool.

</Note>

## Using API

To view the available actions, go to the [Node pools](api:main-api:GET/api/v1/node-pools) API reference.

To switch an existing node pool to **Ranked** or **Proportional**, see [Switching an Existing Node Pool to Ranked or Proportional (API)](#switching-an-existing-node-pool-to-ranked-or-proportional-api).


## Using MCP

The NVIDIA Run:ai MCP server exposes [Cluster and Infrastructure](../../../agents/tools-reference.md#cluster-and-infrastructure) tools to manage node pools via natural language:

* `list_node_pools` - list a cluster's node pools, their default status, lifecycle phase, and network topology
* `manage_node_pool` - create, update, or delete a node pool

See [AI Agents](../../../agents/overview.md) for setup.
