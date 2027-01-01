# Projects

Researchers submit AI workloads to NVIDIA Run:ai. To control how resources are allocated and prioritized across teams and initiatives, NVIDIA Run:ai uses [Projects](../adapting-ai-initiatives.md#mapping-your-organization) as the primary organization management unit. Projects allow administrators to define resource quotas, scheduling behavior, access controls, and policy enforcement, while logically separating workloads between different organizational efforts.

A project can represent a team, an individual user, or a specific initiative, and can be assigned dedicated GPU and CPU quotas, scheduling rules, and permissions. Projects can also be grouped into [departments](departments.md) to reflect the organizational hierarchy and enable centralized resource governance.

For example, a team working on a face-recognition initiative might collaborate under a shared project named `face-recognition-2024`. Alternatively, each team member can be assigned an individual project with a personal resource quota to ensure predictable and isolated resource usage.

## Projects Table

The Projects table can be found under **Organization** in the NVIDIA Run:ai platform.

The Projects table provides a list of all projects defined for a specific cluster, and allows you to manage them. You can switch between clusters by selecting your cluster using the filter at the top.

<figure><img src="../../../assets/projects-new.png" alt=""/><figcaption></figcaption></figure>

The Projects table consists of the following columns:

| Column                                          | Description                                                                                                                                                                                                                                                                                                                                                                                           |
| ----------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Project                                         | The name of the project                                                                                                                                                                                                                                                                                                                                                                               |
| Description                                     | A description of the project                                                                                                                                                                                                                                                                                                                                                                          |
| Department                                      | The name of the parent department. Several projects may be grouped under a department.                                                                                                                                                                                                                                                                                                                |
| Cluster                                         | The cluster that the project is associated with                                                                                                                                                                                                                                                                                                                                                       |
| Status                                          | The Project creation status. Projects are manifested as Kubernetes namespaces. The project status represents the Namespace creation status.                                                                                                                                                                                                                                                           |
| Node pool(s)                                    | The node pools associated with the project. By default, a new project is associated with all node pools within its associated cluster. Administrators can change the node pools’ quota parameters for a project. Click the values under this column to view the list of node pools with their parameters (as described below).                                                                        |
| Subject(s)                                      | The Subject(s) with access to the project (User, SSO Group, Service account, or All authenticated users and service accounts). Click the values under this column to view the list of subjects with their parameters (as described below). This column is only viewable if your role in the NVIDIA Run:ai platform allows you those permissions.                                                                                                              |
| GPU quota                                       | The GPU quota allocated to the project. This number represents the sum of all node pools’ GPU quota allocated to this project. Only node pools in **Guaranteed quota** mode contribute to this number. |
| Allocated GPUs                                  | The total number of GPUs allocated by successfully scheduled workloads under this project                                                                                                                                                                                                                                                                                                             |
| Avg. GPU allocation                             | The average number of GPU devices allocated by workloads submitted within this project, based on the selected time range                                                                                                                                                                                                                                                                              |
| Avg. GPU utilization                            | The average percentage of GPU utilization across all workloads submitted within this project, based on the selected time range                                                                                                                                                                                                                                                                        |
| Avg. GPU memory utilization                     | The average percentage of GPU memory usage across all workloads submitted within this project, based on the selected time range                                                                                                                                                                                                                                                                       |
| Allocated CPUs (Cores)                          | The total number of CPU cores allocated by workloads submitted within this project. (This column is available when **CPU quota** is turned on in the **ADVANCED SETTINGS** of a **Guaranteed quota** node pool.)                                                                                                                                                                                                                          |
| Allocated CPU memory                            | The total number of CPUs allocated by successfully scheduled workloads under this project. (This column is available when **CPU quota** is turned on in the **ADVANCED SETTINGS** of a **Guaranteed quota** node pool.)                                                                                                                                                                                                                   |
| GPU allocation ratio                            | The ratio of Allocated GPUs to GPU quota. This number reflects how well the project’s GPU quota is utilized by its descendent workloads. A number higher than 100% indicates the project is using over quota GPUs.                                                                                                                                                                                    |
| CPU allocation ratio                            | The ratio of Allocated CPUs (cores) to CPU quota (cores). This number reflects how much the project’s ‘CPU quota’ is utilized by its descendent workloads. A number higher than 100% indicates the project is using over quota CPU cores. (This column is available when **CPU quota** is turned on in the **ADVANCED SETTINGS** of a **Guaranteed quota** node pool.) |
| CPU memory allocation ratio                     | The ratio of Allocated CPU memory to CPU memory quota. This number reflects how well the project’s ‘CPU memory quota’ is utilized by its descendent workloads. A number higher than 100% indicates the project is using over quota CPU memory. (This column is available when **CPU quota** is turned on in the **ADVANCED SETTINGS** of a **Guaranteed quota** node pool.) |
| CPU quota (Cores)                               | CPU quota allocated to this project. (This column is available when **CPU quota** is turned on in the **ADVANCED SETTINGS** of a **Guaranteed quota** node pool.) This number represents the sum of all node pools’ CPU quota allocated to this project. The ‘unlimited’ value means the CPU (cores) quota is not bounded and workloads using this project can use as many CPU (cores) resources as they need (if available).             |
| CPU memory quota                                | CPU memory quota allocated to this project. (This column is available when **CPU quota** is turned on in the **ADVANCED SETTINGS** of a **Guaranteed quota** node pool.) This number represents the sum of all node pools’ CPU memory quota allocated to this project. The ‘unlimited’ value means the CPU memory quota is not bounded and workloads using this Project can use as much CPU memory resources as they need (if available). |
| Node type (affinity) - Training                 | The list of NVIDIA Run:ai node-affinities. Any training workload submitted within this project must specify one of those NVIDIA Run:ai node affinities, otherwise it is not submitted.                                                                                                                                                                                                                |
| Node type (affinity) - Workspaces               | The list of NVIDIA Run:ai node-affinities. Any interactive (workspace) workload submitted within this project must specify one of those NVIDIA Run:ai node affinities, otherwise it is not submitted.                                                                                                                                                                                                 |
| Idle GPU time limit - Training                  | The time in days:hours:minutes after which the project stops a training workload not using its allocated GPU resources.                                                                                                                                                                                                                                                                               |
| Idle GPU time limit - preemptible workspaces    | The time in days:hours:minutes after which the project stops a preemptible interactive (workspace) workload not using its allocated GPU resources.                                                                                                                                                                                                                                                    |
| Idle GPU time limit - non-preemptible workspaces | The time in days:hours:minutes after which the project stops a non-preemptible interactive (workspace) workload not using its allocated GPU resources..                                                                                                                                                                                                                                               |
| Training time limit                             | The duration in days:hours:minutes after which the project stops a training workload                                                                                                                                                                                                                                                                                                                  |
| Workspaces time limit                           | The duration in days:hours:minutes after which the project stops an interactive (workspace) workload                                                                                                                                                                                                                                                                                                  |
| Creation time                                   | The timestamp for when the project was created                                                                                                                                                                                                                                                                                                                                                        |
| Workload(s)                                     | The list of workloads associated with the project. Click the values under this column to view the list of workloads with their resource parameters (as described below).                                                                                                                                                                                                                              |

### Node Pools with Quota Associated with the Project

Click one of the values of the Node pool(s) column, to view the list of node pools and their parameters.

| Column                     | Description                                                                                                                                                                                                                                                                                                                                                                                    |
| -------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Node pool                  | The name of the node pool is given by the administrator during node pool creation. All clusters have a default node pool created automatically by the system and named ‘default’.                                                                                                                                                                                                              |
| Order of priority          | The default order in which the Scheduler uses node pools to schedule a workload. This is used only if the order of priority of node pools is not set in the workload during submission, either by an admin policy or the user. An empty value means the node pool is not part of the project’s default list, but can still be chosen by an admin policy or the user during workload submission. The column is shown only when the project has more than one node pool. |
| GPU quota                  | The amount of GPU quota the administrator dedicated to the project for this node pool (floating number, e.g. 2.3 means 230% of GPU capacity). The value is 0 in **Proportional** and **Ranked** node pools, which have no guaranteed quota. |
| Project priority           | The project's scheduling rank compared to other projects in the same department and same node pool                                                                                                                                                                                                                                                                                             |
| Over quota weight          | Represents the relative weight used to calculate the amount of non-guaranteed overage resources a project can get on top of its quota in this node pool. Unused resources are split between projects that require the use of overage resources. The column is named **Over quota** when none of the project's node pools has adjustable weights. |
| Max GPU devices allocation | Represents the maximum GPU device allocation the project can get from this node pool - the maximum sum of quota and over-quota GPUs.                                                                                                                                                                                                                                                           |
| CPU (Cores)                | The amount of CPUs (cores) quota the administrator has dedicated to the project for this node pool (floating number, e.g. 1.3 Cores = 1300 mili-cores). The ‘unlimited’ value means the CPU (Cores) quota is not bounded and workloads using this node pool can use as many CPU (Cores) resources as they require, (if available). The column is shown only when **CPU quota** is turned on in a **Guaranteed quota** node pool. |
| CPU memory                 | The amount of CPU memory quota the administrator has dedicated to the project for this node pool (floating number, in MB or GB). The ‘unlimited’ value means the CPU memory quota is not bounded and workloads using this node pool can use as much CPU memory resource as they need (if available). The column is shown only when **CPU quota** is turned on in a **Guaranteed quota** node pool. |
| Allocated GPUs             | The actual amount of GPUs allocated by workloads using this node pool under this project. The number of allocated GPUs may temporarily surpass the GPU quota if over quota is used.                                                                                                                                                                                                            |
| Allocated CPU (Cores)      | The actual amount of CPUs (cores) allocated by workloads using this node pool under this project. The number of allocated CPUs (cores) may temporarily surpass the CPUs (Cores) quota if over quota is used. The column is shown only when **CPU quota** is turned on in a **Guaranteed quota** node pool. |
| Allocated CPU memory       | The actual amount of CPU memory allocated by workloads using this node pool under this Project. The number of Allocated CPU memory may temporarily surpass the CPU memory quota if over quota is used. The column is shown only when **CPU quota** is turned on in a **Guaranteed quota** node pool. |

### Subjects Authorized for the Project

Click one of the values in the Subject(s) column, to view the list of subjects and their parameters. This column is only viewable, if your role in the NVIDIA Run:ai system affords you those permissions.

| Column        | Description                                                                                                                                                                                                              |
| ------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Subject       | The User, SSO Group, or Service account assigned with a role in the scope of this project. Not applicable when Type is All authenticated users and service accounts.                                                                                                                                  |
| Type          | The type of subject assigned to the access rule (User, SSO Group, Service account, or All authenticated users and service accounts)                                                                                                                                    |
| Scope         | The scope of this project in the organizational tree. Click the name of the scope to view the organizational tree diagram, you can only view the parts of the organizational tree for which you have permission to view. |
| Role          | The role assigned to the subject, in this project’s scope                                                                                                                                                                |
| Authorized by | The user who granted the access rule                                                                                                                                                                                     |
| Last updated  | The last time the access rule was updated                                                                                                                                                                                |

### Workloads Associated with the Project

Click one of the values of Workload(s) column, to view the list of workloads and their parameters

| Column                  | Description                                                                                                                                                                                      |
| ----------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Workload                | The name of the workload, given during its submission. Optionally, an icon describing the type of workload is also visible                                                                       |
| Type                    | The type of the workload, e.g. Workspace, Training, Inference                                                                                                                                    |
| Status                  | The state of the workload and time elapsed since the last status change                                                                                                                          |
| Created by              | The subject that created this workload                                                                                                                                                           |
| Running/ requested pods | The number of running pods out of the number of requested pods for this workload. e.g. a distributed workload requesting 4 pods but may be in a state where only 2 are running and 2 are pending |
| Creation time           | The date and time the workload was created                                                                                                                                                       |
| GPU compute request     | The amount of GPU compute requested (floating number, represents either a portion of the GPU compute, or the number of whole GPUs requested)                                                     |
| GPU memory request      | The amount of GPU memory requested (floating number, can either be presented as a portion of the GPU memory, an absolute memory size in MB or GB, or a MIG profile)                              |
| CPU memory request      | The amount of CPU memory requested (floating number, presented as an absolute memory size in MB or GB)                                                                                           |
| CPU compute request     | The amount of CPU compute requested (floating number, represents the number of requested Cores)                                                                                                  |

### Customizing the Table View

* Filter - Click ADD FILTER, select the column to filter by, and enter the filter values
* Search - Click SEARCH and type the value to search by
* Sort - Click each column header to sort by
* Column selection - Click COLUMNS and select the columns to display in the table
* Download table - Click MORE and then Click Download as CSV. Export to CSV is limited to 20,000 rows.

## Adding a New Project

To create a new project:

1. Click **+NEW PROJECT**
2. In the **Department & name** step, select the **department** under which to create the project. You can view and select only the departments for which your assigned roles grant you permission.
3. Enter a **name** for the project. The name must start with a lowercase letter and can contain only lowercase Latin letters, numbers, and a hyphen ('-'). The name cannot end with a hyphen.
4. Enter a **description** for the project (up to 250 characters).
5. Set the **namespace** associated with the project. Each project is mapped to a Kubernetes namespace in the cluster. All workloads created under this project run in that namespace.
   * **Create from the project name** - NVIDIA Run:ai creates a new namespace in the Kubernetes cluster using the project's name with the `runai-` prefix (`runai-<project-name>`). This is the default.
   * **Enter existing namespace from the cluster** - Enter the name of an existing namespace. The namespace can be associated with only one project and cannot be one of the Kubernetes system default namespaces. You must associate this namespace with the new project using the provided `kubectl` command. Copy the command shown in the UI and run it in your terminal to complete the association.
6. Set the project **administrators**. Project administrators can manage the project. Adding them here enables an access rule scoped to the project:
   * Click **+ ADMINISTRATOR**.
   * Select a **subject** type, and then select one or more subjects.
   * Select a **role**. The default is **Project administrator**.
   * You can remove an administrator you added, or delete one that already exists, by using the buttons next to it.
7. Choose how to proceed:

    * Click **CREATE PROJECT & CLOSE** to create the project, with its administrators, and close the form, without assigning resources. In each node pool, the project starts with the initial values that match the node pool's [scheduling mode](../scheduling-modes.md). You can change them later in the **GPU allocation** step.
    * Click **CREATE PROJECT & CONTINUE** to create the project, with its administrators, and continue to the **GPU allocation** step to assign resources and scheduling behavior.

### GPU Allocation

In the **GPU allocation** step, set how the GPUs of each node pool are divided between the projects of the department. The table, and the settings in it, depend on the **scheduling mode** of the node pool. The scheduling mode is set on the node pool. For details about each mode, see [Scheduling Modes](../scheduling-modes.md).

1. Review the **node pools** available to the project. The list includes the node pools of the project’s cluster. By default, a project follows the node pool order of its department, and you can change the order for the project.
2. Use the arrows to set the default order by which workloads are scheduled onto the **node pools**. Workloads try the first (top) node pool and then move to the next available one. Workload submitters can override this order.

    <Note><p><strong>Note</strong></p><ul><li>You can change the order of node pools only in the <strong>GPU allocation</strong> step.</li><li>The order of node pools can be overridden during workload submission by an admin policy or by the user.</li></ul></Note>
3. Select a node pool. Above the table, the capacity of the node pool is shown. It depends on the scheduling mode of the node pool:
   * **Proportional** - **Department / Node pool capacity** shows the approximate number of GPUs that the weight of the department gives it out of the GPUs of the node pool, for example ~4/16 GPUs. Capacity is allocated by department weight and is not guaranteed.
   * **Ranked** - **Total node pool capacity** shows the GPUs of the node pool.
   * **Guaranteed quota** - **Department / Node pool capacity** shows the Guaranteed GPUs of the department out of the GPUs of the node pool, for example 8/16 GPUs.
4. The table lists the projects of the department in the node pool, with the current project marked **Current**. Set the values in the table for the project, following the steps for the scheduling mode of the node pool: [Proportional](#proportional-mode), [Ranked](#ranked-mode), or [Guaranteed Quota](#guaranteed-quota-mode). In every mode, you can also:
   * Click **Add filter** to filter the projects by name, and click **APPLY**. In **Ranked** and **Guaranteed quota** modes, you can also filter by rank.
   * Click **SEARCH** to find a project.
   * Click **ADVANCED SETTINGS** to view the node pool settings. They are read-only here and are set in the node pool, as described in [Node Pools](../resources/node-pools.md#setting-the-scheduling-mode).
   * Turn on **Simulate workload demand** to preview how the GPUs would be divided. For more details, see [Simulating Workload Demand](#simulating-workload-demand).
   * Click **RESET** to discard your unsaved changes.
5. The steps for each scheduling mode apply to the selected node pool. If multiple node pools are configured, repeat them for each node pool.

#### Proportional Mode

In a **Proportional** node pool, projects have no guaranteed quota and no rank. The share of a project depends only on its weight relative to the weights of the other projects.

While you set the following, you can turn on **Simulate workload demand** to preview how the GPUs would be divided. For more details, see [Simulating Workload Demand](#simulating-workload-demand).

1. Set the **Weight** of the project. The weight determines the project's proportional share of the resources. The weight is shown as a percentage of the total weight. Enter a whole number from 0 to 20:
   * Click the **Weight** value of the project
   * Enter the new value
   * Click **APPLY**
2. Set the **Max GPU allocation** of the project. This is the maximum number of GPUs that the project can use from this node pool. The column is shown only when **Max GPU allocation** is turned on in the **ADVANCED SETTINGS** of the node pool. When it is off, the maximum is unlimited. To set a limit:
   * Click the **Max GPU allocation** value of the project
   * Enter the maximum number of GPUs
   * Click **APPLY**

   Clearing the value sets the maximum back to **Unlimited**.
3. Click **SAVE** to save the changes of the selected node pool. When the project has only one node pool, click **SAVE & CONTINUE**.

#### Ranked Mode

In a **Ranked** node pool, higher-ranked projects receive GPU resources first. Remaining capacity goes to lower-ranked ones, in rank order, and projects in the same rank share the GPUs by weight. Projects have no guaranteed quota.

While you set the following, you can turn on **Simulate workload demand** to preview how the GPUs would be divided. For more details, see [Simulating Workload Demand](#simulating-workload-demand).

1. Rank projects in the order in which their workloads will be scheduled. The highest rank receives over-quota capacity first. Unused capacity flows down to the next rank, where it is distributed proportionally by weight within the rank. The table groups projects by rank, and by default all projects are in the **Medium low** rank. Select projects to move them to another rank:
   * Select one or more projects
   * Click **MOVE TO RANK**
   * Select the **Destination rank**
   * Click **MOVE \<n> PROJECTS** to confirm the change

   To learn more about ranks, see [The NVIDIA Run:ai Scheduler: concepts and principles](../../runai-scheduler/scheduling/concepts-and-principles.md#project-and-department-rank).
2. Set the **Weight within rank** of the project. The weight determines the project's proportional share of the over-quota resources within its rank. Unused capacity flows down to the next rank, where it is distributed by weight. The weight is shown as a percentage of the total weight in the rank. Enter a whole number from 0 to 20:
   * Click the **Weight within rank** value of the project
   * Enter the new value
   * Click **APPLY**
3. Set the **Max GPU allocation** of the project. This is the maximum number of GPUs that the project can use from this node pool. The column is shown only when **Max GPU allocation** is turned on in the **ADVANCED SETTINGS** of the node pool. When it is off, the maximum is unlimited. To set a limit:
   * Click the **Max GPU allocation** value of the project
   * Enter the maximum number of GPUs
   * Click **APPLY**

   Clearing the value sets the maximum back to **Unlimited**.
4. Click **SAVE** to save the changes of the selected node pool. When the project has only one node pool, click **SAVE & CONTINUE**.

#### Guaranteed Quota Mode

In a **Guaranteed quota** node pool, each project has a guaranteed GPU quota. The project first receives its quota, up to the amount that its workloads request. Any unused quota is redistributed by rank and weight.

While you set the following, you can turn on **Simulate workload demand** to preview how the GPUs would be divided. For more details, see [Simulating Workload Demand](#simulating-workload-demand).

1. Set the **Guaranteed GPUs** of the project. These GPUs are guaranteed to the project and allocated before any sharing whenever its workloads request them. Cluster conditions such as fragmentation can occasionally prevent the full quota from being allocated. Across all projects, quota should not exceed the department's quota:
   * Click the **Guaranteed GPUs** value of the project
   * Enter the new value
   * Click **APPLY**

   <Note>

   **Note**

   * You can assign projects a total quota above the department's quota. Projects may not receive their full guaranteed quota.
   * When **Limit projects from exceeding department quota** is turned on in **General settings**, the total quota of the projects cannot exceed the department's quota.
   * When the department's quota is **Unlimited**, there is no limit on the quota of its projects.

   </Note>
2. Rank projects in the order in which their workloads will be scheduled. The highest rank receives over-quota capacity first. Unused capacity flows down to the next rank, where it is distributed proportionally by weight within the rank. Select projects to move them to another rank:
   * Select one or more projects
   * Click **MOVE TO RANK**
   * Select the **Destination rank**
   * Click **MOVE \<n> PROJECTS** to confirm the change

   To learn more about ranks, see [The NVIDIA Run:ai Scheduler: concepts and principles](../../runai-scheduler/scheduling/concepts-and-principles.md#project-and-department-rank).
3. Review the **Weight within rank** of the project. The weight determines the project's proportional share of the over-quota resources within its rank. Unused capacity flows down to the next rank, where it is distributed by weight. The weight is shown as a percentage of the total weight in the rank. How the weight is set depends on the **Weight within rank** setting of the node pool, which you can view in **ADVANCED SETTINGS**:
   * **Automatic** - The weight is calculated from the **Guaranteed GPUs** of the project, and you cannot change it. With 0 **Guaranteed GPUs**, the minimum weight is `0.01`.
   * **Custom** - You set the weight of the project. Click the **Weight within rank** value of the project, enter the new value, and click **APPLY**. A newly created project starts with a weight of `2`. When you switch an existing node pool with guaranteed quota to **Custom**, the weights start from the existing quotas.
4. Set the **Max GPU allocation** of the project. This is the upper limit of GPUs that the project can consume from this node pool, combining assigned quota and over-quota. The **Max GPU allocation** of a project must be equal to or above its **Guaranteed GPUs**. The column is shown only when **Max GPU allocation** is turned on in the **ADVANCED SETTINGS** of the node pool. When it is off, the maximum is unlimited. To set a limit:
   * Click the **Max GPU allocation** value of the project
   * Enter the maximum number of GPUs
   * Click **APPLY**

   Clearing the value sets the maximum back to **Unlimited**.
5. Click **SAVE** to save the changes of the selected node pool. When the project has only one node pool, click **SAVE & CONTINUE**.

#### Simulating Workload Demand

Turn on **Simulate workload demand** in the **Result** column to preview how the GPUs would be divided. Hover over the result bar of a project to see:

* **Guaranteed GPU allocation** - The Guaranteed GPUs of the project. Shown in **Guaranteed quota** mode.
* **Weight within rank** - The weight of the project as a percentage of the total weight in its rank. In **Proportional** mode, the field is **Weight**.
* **Max GPU allocation** - The maximum number of GPUs that the project can use. Shown when the **Max GPU allocation** toggle is on.
* **Expected guaranteed GPU allocation** - The GPUs of its quota that the project would receive. Shown in **Guaranteed quota** mode.
* **Expected over-quota GPU allocation** - The GPUs that the project would receive above its quota. In **Proportional** and **Ranked** modes, this is **Expected GPU allocation**.
* **Unmet GPU demand** - The part of the simulated demand that the project would not receive.
* **Simulated real-time GPU demand** - The demand that the simulation uses for the project. By default, it is half of the GPUs of the node pool. To change it, drag the demand. The toggle is turned off when the node pool has no GPUs.

The simulation does not use the real-time demand of your running workloads. It does not reflect the GPUs that other departments are using now, or the GPUs that departments with a higher rank currently ask for. Instead, each project asks for the simulated demand, which is half of the GPUs of the node pool by default, or the value that you drag. As a result, the simulated GPUs of a project can be higher than the department capacity shown above the table.

### CPU Allocation

Assign CPU resources (cores and memory) to the project and define the maximum CPU usage per node pool. This step is displayed only when at least one node pool is in **Guaranteed quota** mode with **CPU quota** turned on in its **ADVANCED SETTINGS**. Node pools without CPU quota are disabled in the node pool list.

1. Set the number of **CPUs (Cores)** the project can use in the selected node pool. By default, CPU cores are set to **Unlimited**, allowing the project to consume any available CPU resources in the node pool. Enter a **number**.
2.  Set the amount of **CPU memory** available to the project in the selected node pool. By default, CPU memory is set to **Unlimited**, allowing the project to consume any available CPU resources in the node pool. Enter a **number** and select a unit (**MB**, **MiB**, or **GB**).

    <Note><p><strong>Note</strong></p><ul><li><p>If the department’s quota is limited, project behavior depends on whether the <strong>Limit projects from exceeding department quota</strong> is enabled/disabled via <strong>General settings</strong>:</p><ul><li>If disabled, you can assign projects a CPU quota that exceeds the department quota. The department quota is not enforced.</li><li>If enabled, the project’s assigned CPU quota must remain within the department quota. You cannot assign more CPU resources than the department has available.</li></ul></li><li>When <strong>CPU quota</strong> is turned off in the node pool, the CPU quotas of the project in that node pool are removed. Running workloads are not affected.</li></ul></Note>
3. These steps apply to the selected node pool. If multiple node pools are configured, repeat the process for each.
4. Click **SAVE & CONTINUE**


### Scheduling Rules

Scheduling rules control how compute resources are used by workloads. The restrict either the resources (nodes) on which workloads can run or the duration of the run time. Scheduling rules are set for projects and apply to specific workload types. By default, projects inherit scheduling rules from their parent department. Project-level scheduling rules can be used to add or override restrictions for workloads in that project. See [Scheduling rules](../../policies/scheduling-rules.md) for more details.

1. Click **+RULE**
2. Select a rule type from the dropdown:
   1. **+ Idle GPU timeout** - Limit the duration of a workload whose GPU is idle
   2. **+ Workload time limit** - Set a time limit for workspaces regardless of their activity (e.g., stop the workspace after 1 day of work)
   3. **+ Node type (Affinity**) - Limit workloads to run on specific node types
3. For each rule, select the **workload type(s)** to which the rule applies and configure the rule parameters
4. Click **SAVE & CONTINUE**

Once scheduling rules are set for a project, all matching workloads associated with the project have the restrictions applied to them, as defined, when the workload is submitted. New scheduling rules added to a project are not applied over previously created workloads associated with that project.

<Note>

**Note**

* When editing a scheduling rule within a project, you can only **tighten** rules inherited from the department (for example, by setting a shorter time limit).
* Scheduling rules defined at the department level **cannot be deleted** from within a project.

</Note>

### Access Rules

1. Click **+ACCESS RULE**
2. Select a subject - **User, SSO Group, Service account**, or **All authenticated users and service accounts**
3. Select or enter the subject identifier. You can define up to 10 subjects of the selected type. Not applicable when the subject is All authenticated users and service accounts:
   * **User email** for a local user created in NVIDIA Run:ai or for SSO user as recognized by the IDP
   * **Group name** as recognized by the IDP
   * **Service account name** as created in NVIDIA Run:ai
4. Select a **role**
5. Click **SAVE RULE**
6. Click **CLOSE**

## Editing a Project

1. Select the project you want to edit
2. Click **EDIT**
3. From the dropdown menu, select the form you want to modify: **Description**, **GPU allocation**, **CPU allocation**, **Scheduling rules**, or **Access rules**
4. Update the settings and save them:
   * In the **Description** form, click **SAVE & CLOSE** to save and close the form, or **SAVE & CONTINUE** to save and move to the next form.
   * In the **GPU allocation** and **CPU allocation** forms, click **SAVE** to save the changes of the selected node pool. When the project has only one node pool, click **SAVE & CLOSE** or **SAVE & CONTINUE**.
   * In the **Scheduling rules** form, click **SAVE & CONTINUE**.
   * In the **Access rules** form, rules are saved as you add them, and you click **CLOSE** when you finish.

<Note>

**Note**

When editing a project:

* You can navigate directly to a specific form without completing the full project creation flow again.
* Changes apply only to the selected form; previously configured settings in other forms remain unchanged.
* If you leave a form that has unsaved changes, you are asked to save or discard them.
* In the **Description** form, only the description and administrators can be changed. The department, name, and namespace cannot be modified after the project is created.
* The **CPU allocation** form is available only when at least one node pool has **CPU quota** turned on.
* When **Limit projects from exceeding department quota** is turned on in **General settings**, you cannot reduce GPU and CPU quotas below the quotas currently consumed by **non-preemptible** workloads.

</Note>

## Viewing a Project’s Policy

To view the policy of a project:

1. Select the project for which you want to view its [policies](../../policies/native-workload-policies.md). This option is only active for projects with defined policies in place.
2. Click **VIEW POLICY** and select the workload type for which you want to view the policies
3. In the Policy form, view the workload rules that are enforcing your project for the selected workload type as well as the defaults:
   * **Parameter** - The workload submission parameter that Rules and Defaults are applied to
   * **Type (applicable for data sources only)** - The data source type (Git, S3, nfs, pvc etc.)
   * **Default** - The default value of the Parameter
   * **Rule** - Set up constraints on workload policy fields
   * **Source** - The origin of the applied policy (cluster, department or project)

<Note>

**Note**

The policy affecting the project consists of rules and defaults. Some of these rules and defaults may be derived from policies of a parent cluster and/or department (source). You can see the source of each rule in the policy form.

</Note>

## Deleting a Project

To delete a project:

1. Select the project you want to delete
2. Click **DELETE**
3. On the dialog, click **DELETE** to confirm

<Note>

**Note**

**Clusters < v2.20**

Deleting a project does not delete its associated namespace, any of the workloads running using this namespace, or the policies defined for this project. However, any assets created in the scope of this project such as compute resources, environments, data sources, templates and credentials, are permanently deleted from the system.

**Clusters >=v2.20**

Deleting a project does not delete its associated namespace, but will attempt to delete it’s associated workloads and assets. Any assets created in the scope of this project such as compute resources, environments, data sources, templates and credentials, are permanently deleted from the system.

</Note>

## Using CLI

To view the available actions on projects, see the project [CLI v2 reference](../../../reference/cli/runai/runai_project.md).

## Using API

To view the available actions, go to the [Projects](api:main-api:GET/api/v1/org-unit/projects) API reference.


## Using MCP

The NVIDIA Run:ai MCP server exposes [Resources and Organization](../../../agents/tools-reference.md#resources-and-organization) tools to manage projects via natural language:

* `list_projects` - list projects by name, count, or parent department
* `list_project_resources` - see a project's configured and allocated GPU, CPU, and memory quota per node pool
* `get_org_unit_metrics` - track a project's GPU, CPU, and memory allocation and utilization over time, and the input and output token totals of its vLLM workloads
* `manage_org_unit` - create, update, or delete a project, including quota per node pool

See [AI Agents](../../../agents/overview.md) for setup.
