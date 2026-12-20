# Departments

Departments group multiple projects under a shared organizational scope. By organizing projects into a department, you can manage resources and governance at scale, for example, by allocating quotas across a set of projects, applying policies at the department level, and creating assets that can be shared across all projects (or selected descendant projects) within the department.

For example, in an academic environment, a department can be the Physics Department grouping various projects (AI Initiatives) within the department, or grouping projects where each project represents a single student.

## Departments Table

The Departments table can be found under **Organization** in the NVIDIA Run:ai platform.

The Departments table lists all departments defined for a specific cluster and allows you to manage them. You can switch between clusters by selecting your cluster using the filter at the top.

<figure><img src="../../../assets/departments-new.png" alt=""/><figcaption></figcaption></figure>

The Departments table consists of the following columns:

| Column                      | Description                                                                                                                                                                                                                                                                                                                                                                                           |
| --------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Department                  | The name of the department                                                                                                                                                                                                                                                                                                                                                                            |
| Description                 | A description of the department                                                                                                                                                                                                                                                                                                                                                                       |
| Node pool(s)                | The node pools associated with this department. By default, all node pools within a cluster are associated with each department. Administrators can change the node pools’ quota parameters for a department. Click the values under this column to view the list of node pools with their parameters (as described below)                                                                            |
| Cluster                     | The cluster that the department is associated with                                                                                                                                                                                                                                                                                                                                                    |
| Project(s)                  | List of projects associated with this department                                                                                                                                                                                                                                                                                                                                                      |
| Subject(s)                  | The Subject(s) with access to the department (User, SSO Group, Service account, or All authenticated users and service accounts). Click the values under this column to view the list of subjects with their parameters (as described below). This column is only viewable if your role in NVIDIA Run:ai platform allows you those permissions.                                                                                                                  |
| GPU quota                   | GPU quota associated with the department. Only node pools in **Guaranteed quota** mode contribute to this number. |
| Allocated GPUs              | The total number of GPUs allocated by successfully scheduled workloads in projects associated with this department                                                                                                                                                                                                                                                                                    |
| Avg. GPU allocation         | The average number of GPU devices allocated by workloads submitted within this department, based on the selected time range.                                                                                                                                                                                                                                                                          |
| Avg. GPU utilization        | The average percentage of GPU utilization across all workloads submitted within this department, based on the selected time range.                                                                                                                                                                                                                                                                    |
| Avg. GPU memory utilization | The average percentage of GPU memory usage across all workloads submitted within this department, based on the selected time range.                                                                                                                                                                                                                                                                   |
| Allocated CPUs (Core)       | The total number of CPU cores allocated by workloads submitted within this department. (This column is available when **CPU quota** is turned on in the **ADVANCED SETTINGS** of a **Guaranteed quota** node pool.)                                                                                                                                                                                                                          |
| Allocated CPU Memory        | The total number of CPUs allocated by successfully scheduled workloads under this department. (This column is available when **CPU quota** is turned on in the **ADVANCED SETTINGS** of a **Guaranteed quota** node pool.)                                                                                                                                                                                                                   |
| GPU allocation ratio        | The ratio of Allocated GPUs to GPU quota. This number reflects how well the department’s GPU quota is utilized by its descendant projects. A number higher than 100% means the department is using over quota GPUs. A number lower than 100% means not all projects are utilizing their quotas. A quota becomes allocated once a workload is successfully scheduled.                                  |
| CPU allocation ratio        | The ratio of Allocated CPUs (cores) to CPU quota (cores). This number reflects how much the department’s ‘CPU quota’ is utilized by its descendent workloads. A number higher than 100% indicates the project is using over quota CPU cores.                                                                                                                                                             |
| CPU memory allocation ratio | The ratio of Allocated CPU memory to CPU memory quota. This number reflects how well the department’s ‘CPU memory quota’ is utilized by its descendent workloads. A number higher than 100% indicates the project is using over quota CPU memory.                                                                                                                                                        |
| CPU quota (Cores)           | CPU quota allocated to this department. (This column is available when **CPU quota** is turned on in the **ADVANCED SETTINGS** of a **Guaranteed quota** node pool.) This number represents the sum of all node pools’ CPU quota allocated to this department. The ‘unlimited’ value means the CPU (cores) quota is not bounded and workloads using this department can use as many CPU (cores) resources as they need (if available).             |
| CPU memory quota            | CPU memory quota allocated to this department. (This column is available when **CPU quota** is turned on in the **ADVANCED SETTINGS** of a **Guaranteed quota** node pool.) This number represents the sum of all node pools’ CPU memory quota allocated to this department. The ‘unlimited’ value means the CPU memory quota is not bounded and workloads using this department can use as much CPU memory resources as they need (if available). |
| Creation time               | The timestamp for when the department was created                                                                                                                                                                                                                                                                                                                                                     |
| Workload(s)                 | The list of workloads under projects associated with this department. Click the values under this column to view the list of workloads with their resource parameters (as described below)                                                                                                                                                                                                            |

### Projects Associated with the Department

Click one of the values of Projects(s) column, to view the list of workloads and their parameters.

| Column                | Description                                                                                                                                                                                                                                                                                                                                                                                           |
| --------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Project               | The name of the project                                                                                                                                                                                                                                                                                                                                                                               |
| GPU quota             | The GPU quota allocated to the project. This number represents the sum of all node pools’ GPU quota allocated to this project. Only node pools in **Guaranteed quota** mode contribute to this number. |
| CPU quota (Cores)     | CPU quota allocated to this project. (This column is available when **CPU quota** is turned on in the **ADVANCED SETTINGS** of a **Guaranteed quota** node pool.) This number represents the sum of all node pools’ CPU quota allocated to this project. The ‘unlimited’ value means the CPU (cores) quota is not bounded and workloads using this project can use as many CPU (cores) resources as they need (if available).             |
| CPU memory quota      | CPU memory quota allocated to this project. (This column is available when **CPU quota** is turned on in the **ADVANCED SETTINGS** of a **Guaranteed quota** node pool.) This number represents the sum of all node pools’ CPU memory quota allocated to this project. The ‘unlimited’ value means the CPU memory quota is not bounded and workloads using this Project can use as much CPU memory resources as they need (if available). |
| Allocated GPUs        | The total number of GPUs allocated by successfully scheduled workloads under this project                                                                                                                                                                                                                                                                                                             |
| Allocated CPUs (Core) | The total number of CPU cores allocated by workloads submitted within this project. (This column is available when **CPU quota** is turned on in the **ADVANCED SETTINGS** of a **Guaranteed quota** node pool.)                                                                                                                                                                                                                          |
| Allocated CPU Memory  | The total number of CPUs allocated by successfully scheduled workloads under this project. (This column is available when **CPU quota** is turned on in the **ADVANCED SETTINGS** of a **Guaranteed quota** node pool.)                                                                                                                                                                                                                   |
| GPU allocation ratio  | The ratio of Allocated GPUs to GPU quota. This number reflects how well the project’s GPU quota is utilized by its descendent workloads. A number higher than 100% indicates the project is using over quota GPUs.                                                                                                                                                                                    |
| CPU allocation ratio  | The ratio of Allocated CPUs (cores) to CPU quota (cores). This number reflects how much the project’s ‘CPU quota’ is utilized by its descendent workloads. A number higher than 100% indicates the project is using over quota CPU cores.                                                                                                                                                             |

### Node Pools with Quota Associated with the Department

Click one of the values of the Node pool(s) column, to view the list of node pools and their parameters.

| Column                     | Description                                                                                                                                                                                                                                                                                                                   |
| -------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Node pool                  | The name of the node pool is given by the administrator during node pool creation. All clusters have a default node pool created automatically by the system and named ‘default’.                                                                                                                                             |
| Order of priority          | The node pool's order of priority for newly created projects under this department. The column is shown only when the department has more than one node pool. |
| GPU quota                  | The amount of GPU quota the administrator dedicated to the department for this node pool (floating number, e.g. 2.3 means 230% of a GPU capacity) The value is 0 in **Proportional** and **Ranked** node pools, which have no guaranteed quota. |
| Department priority        | The department’s scheduling rank relative to other departments sharing the same node pool                                                                                                                                                                                                                                     |
| Over quota weight          | Represents a weight used to calculate the amount of non-guaranteed overage resources a department can get on top of its quota in this node pool. All unused resources are split between departments that require the use of overage resources. The column is named **Over quota** when none of the department's node pools has adjustable weights. |
| Max GPU devices allocation | The maximum GPU device allocation the department can get from this node pool - the maximum sum of quota and over-quota GPUs                                                                                                                                                                                                   |
| CPU (Cores)                | The amount of CPU (cores) quota the administrator has dedicated to the department for this node pool (floating number, e.g. 1.3 Cores = 1300 mili-cores). The ‘unlimited’ value means the CPU (Cores) quota is not bound and workloads using this node pool can use as many CPU (Cores) resources as they need (if available). The column is shown only when **CPU quota** is turned on in a **Guaranteed quota** node pool. |
| CPU memory                 | The amount of CPU memory quota the administrator has dedicated to the department for this node pool (floating number, in MB or GB). The ‘unlimited’ value means the CPU memory quota is not bounded and workloads using this node pool can use as much CPU memory resource as they need (if available). The column is shown only when **CPU quota** is turned on in a **Guaranteed quota** node pool. |
| Allocated GPUs             | The total amount of GPUs allocated by workloads using this node pool under projects associated with this department. The number of allocated GPUs may temporarily surpass the GPU quota of the department if over quota is used.                                                                                              |
| Allocated CPU (Cores)      | The total amount of CPUs (cores) allocated by workloads using this node pool under all projects associated with this department. The number of allocated CPUs (cores) may temporarily surpass the CPUs (Cores) quota of the department if over quota is used. The column is shown only when **CPU quota** is turned on in a **Guaranteed quota** node pool. |
| Allocated CPU memory       | The actual amount of CPU memory allocated by workloads using this node pool under all projects associated with this department. The number of Allocated CPU memory may temporarily surpass the CPU memory quota if over quota is used. The column is shown only when **CPU quota** is turned on in a **Guaranteed quota** node pool. |

### Subjects Authorized for the Department

Click one of the values of the Subject(s) column, to view the list of subjects and their parameters. This column is only viewable if your role in the NVIDIA Run:ai system affords you those permissions.

| Column        | Description                                                                                                                                                                                                                     |
| ------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Subject       | The User, SSO Group, or Service account assigned with a role in the scope of this department. Not applicable when Type is All authenticated users and service accounts.                                                                                                                                      |
| Type          | The type of subject assigned to the access rule (User, SSO Group, Service account, or All authenticated users and service accounts).                                                                                                                                          |
| Scope         | The scope of this department within the organizational tree. Click the name of the scope to view the organizational tree diagram, you can only view the parts of the organizational tree for which you have permission to view. |
| Role          | The role assigned to the subject, in this department’s scope                                                                                                                                                                    |
| Authorized by | The user who granted the access rule                                                                                                                                                                                            |
| Last updated  | The last time the access rule was updated                                                                                                                                                                                       |

<Note>

**Note**

A role given in a certain scope, means the role applies to this scope and any descendant scopes in the organizational tree.

</Note>

### Workloads Associated with the Department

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

## Adding a New Department

To create a new Department:

1. Click **+NEW DEPARTMENT**
2. In the **Cluster & name** step, select the **cluster** under which to create the department.\
   By default, the field contains the current UI context cluster, viewable at the top left side of your screen. You can change the current UI context cluster by clicking the 'Cluster: cluster-name' field and applying another cluster as the UI context. Alternatively, select another cluster from the **Cluster** list in the form.
3. Enter a **name** for the department. Department names must start with a letter and can only contain lower case latin letters, numbers or a hyphen ('-').
4. Enter a **description** for the department (up to 250 characters).
5. Set the department **administrators**. Department administrators can manage the department and its projects. Adding them here enables an access rule scoped to the department:
   * Click **+ ADMINISTRATOR**.
   * Select a **subject** type, and then select one or more subjects.
   * Select a **role**. The default is **Department administrator**. The list shows only the roles you are allowed to assign, which are the **Department administrator** role and custom roles that can update projects.
   * Select at least one subject. You can remove an administrator you added, or delete one that already exists, by using the buttons next to it.
6. Choose how to proceed:

    * Click **CREATE DEPARTMENT & CLOSE** to create the department, with its administrators, and close the form, without assigning resources. In each node pool, the department starts with the initial values that match the node pool's [scheduling mode](../scheduling-modes.md). You can change them later in the **GPU allocation** step.
    * Click **CREATE DEPARTMENT & CONTINUE** to create the department, with its administrators, and continue to the **GPU allocation** step to assign resources and scheduling behavior.

### GPU Allocation

In the **GPU allocation** step, set how the GPUs of each node pool are divided between departments. The table, and the settings in it, depend on the **scheduling mode** of the node pool. The scheduling mode is set on the node pool. For details about each mode, see [Scheduling Modes](../scheduling-modes.md).

1. Review the **node pools** available to the department. The list includes all node pools configured in the platform and represents the department’s default (suggested) configuration. This configuration determines which node pools and priority order are applied to newly created projects in the department. Administrators can override this configuration per project by selecting different node pools and adjusting their order.
2. Use the arrows to set the default order by which workloads are scheduled onto the **node pools**. Workloads try the first (top) node pool and then move to the next available one. Workload submitters can override this order.

    <Note><p><strong>Note</strong></p><ul><li>When no node pools are configured, you can assign quota for the whole department, instead of per node pool. After node pools are created, you can assign quota for each node pool separately.</li><li>The order of node pools can be overridden during workload submission by an admin policy or by the user.</li></ul></Note>
3. Select a node pool. Above the table, the capacity of the node pool is shown. It depends on the scheduling mode of the node pool:
   * **Proportional** - **Department / Node pool capacity** shows the approximate number of GPUs that the department's weight gives it out of the GPUs of the node pool, for example ~4/16 GPUs. Capacity is allocated by department weight and is not guaranteed. The department can use more when other departments leave capacity unused.
   * **Ranked** - **Total node pool capacity** shows the GPUs of the node pool.
   * **Guaranteed quota** - **Department / Node pool capacity** shows the Guaranteed GPUs of the department out of the GPUs of the node pool, for example 0/16 GPUs.
4. The table lists the departments of the node pool, with the current department marked **Current**. Set the values in the table for the department, following the steps for the scheduling mode of the node pool: [Proportional](#proportional-mode), [Ranked](#ranked-mode), or [Guaranteed Quota](#guaranteed-quota-mode). In every mode, you can also:
   * Click **Add filter** to filter the departments by name, and click **APPLY**. In **Ranked** and **Guaranteed quota** modes, you can also filter by rank.
   * Click **SEARCH** to find a department.
   * Click **ADVANCED SETTINGS** to view the node pool settings. They are read-only here and are set in the node pool, as described in [Node Pools](../resources/node-pools.md#setting-the-scheduling-mode).
   * Turn on **Simulate workload demand** to preview how the GPUs would be divided. For more details, see [Simulating Workload Demand](#simulating-workload-demand).
   * Click **RESET** to discard your unsaved changes.
5. The steps for each scheduling mode apply to the selected node pool. If multiple node pools are configured, repeat them for each node pool.

#### Proportional Mode

In a **Proportional** node pool, departments have no guaranteed quota and no rank. The share of a department depends only on its weight relative to the weights of the other departments.

While you set the following, you can turn on **Simulate workload demand** to preview how the GPUs would be divided. For more details, see [Simulating Workload Demand](#simulating-workload-demand).

1. Set the **Weight** of the department. The weight determines the department's proportional share of the resources. A department with 0 guaranteed GPUs gets the minimum weight and receives resources only when others leave them unused. The weight is shown as a percentage of the total weight. Enter a whole number from 0 to 20:
   * Click the **Weight** value of the department
   * Enter the new value
   * Click **APPLY**
2. Set the **Max GPU allocation** of the department. This is the maximum number of GPUs that the department can use from this node pool. The column is shown only when **Max GPU allocation** is turned on in the **ADVANCED SETTINGS** of the node pool. When it is off, the maximum is unlimited. To set a limit:
   * Click the **Max GPU allocation** value of the department
   * Enter the maximum number of GPUs
   * Click **APPLY**
3. Click **SAVE** to save the changes of the selected node pool. When the department has only one node pool, click **SAVE & CONTINUE**.

#### Ranked Mode

In a **Ranked** node pool, higher-ranked departments receive GPU resources first. Remaining capacity goes to lower-ranked ones, in rank order, and departments in the same rank share the GPUs by weight. Departments have no guaranteed quota.

While you set the following, you can turn on **Simulate workload demand** to preview how the GPUs would be divided. For more details, see [Simulating Workload Demand](#simulating-workload-demand).

1. Rank departments in the order in which their workloads will be scheduled. The highest rank receives over-quota capacity first. Unused capacity flows down to the next rank, where it is distributed proportionally by weight within the rank. The table groups departments by rank, and by default all departments are in the **Medium low** rank. Select departments to move them to another rank:
   * Select one or more departments
   * Click **MOVE TO RANK**
   * Select the **Destination rank**
   * Click **MOVE \<n> DEPARTMENTS** to confirm the change

   To learn more about ranks, see [The NVIDIA Run:ai Scheduler: concepts and principles](../../runai-scheduler/scheduling/concepts-and-principles.md#project-and-department-rank).
2. Set the **Weight within rank** of the department. The weight determines the department's proportional share of the over-quota resources within its rank. Unused capacity flows down to the next rank, where it is distributed by weight. The weight is shown as a percentage of the total weight in the rank. Enter a whole number from 0 to 20:
   * Click the **Weight within rank** value of the department
   * Enter the new value
   * Click **APPLY**
3. Set the **Max GPU allocation** of the department. This is the maximum number of GPUs that the department can use from this node pool. The column is shown only when **Max GPU allocation** is turned on in the **ADVANCED SETTINGS** of the node pool. When it is off, the maximum is unlimited. To set a limit:
   * Click the **Max GPU allocation** value of the department
   * Enter the maximum number of GPUs
   * Click **APPLY**
4. Click **SAVE** to save the changes of the selected node pool. When the department has only one node pool, click **SAVE & CONTINUE**.

#### Guaranteed Quota Mode

In a **Guaranteed quota** node pool, each department has a guaranteed GPU quota. The department first receives its quota, up to the amount that its workloads request. Any unused quota is redistributed by rank and weight.

While you set the following, you can turn on **Simulate workload demand** to preview how the GPUs would be divided. For more details, see [Simulating Workload Demand](#simulating-workload-demand).

1. Set the **Guaranteed GPUs** of the department. These GPUs are guaranteed to the department and allocated before any sharing whenever its workloads request them. Cluster conditions such as fragmentation can occasionally prevent the full quota from being allocated. Across all departments, quota cannot exceed the node pool's capacity:
   * Click the **Guaranteed GPUs** value of the department
   * Enter the new value
   * Click **APPLY**

   <Note>

   **Note**

   * When the total quota of all departments exceeds the node pool's capacity, the form shows a warning above the table. Departments may not receive their full guaranteed quota.
   * When you enter a quota below the quota already assigned to the projects of the department, the form warns you and shows the minimum quota that you can enter to remain within the limit. When **Limit projects from exceeding department quota** is turned on in **General settings**, you cannot save a quota below that minimum.

   </Note>
2. Rank departments in the order in which their workloads will be scheduled. The highest rank receives over-quota capacity first. Unused capacity flows down to the next rank, where it is distributed proportionally by weight within the rank. Select departments to move them to another rank:
   * Select one or more departments
   * Click **MOVE TO RANK**
   * Select the **Destination rank**
   * Click **MOVE \<n> DEPARTMENTS** to confirm the change

   To learn more about ranks, see [The NVIDIA Run:ai Scheduler: concepts and principles](../../runai-scheduler/scheduling/concepts-and-principles.md#project-and-department-rank).
3. Review the **Weight within rank** of the department. The weight determines the department's proportional share of the over-quota resources within its rank. Unused capacity flows down to the next rank, where it is distributed by weight. A department with 0 guaranteed GPUs gets the minimum weight and receives resources only when higher ranks or other departments in its rank leave capacity unused. The weight is shown as a percentage of the total weight in the rank. How the weight is set depends on the **Weight within rank** setting of the node pool, which you can view in **ADVANCED SETTINGS**:
   * **Automatic** - The weight is calculated from the **Guaranteed GPUs** of the department, and you cannot change it.
   * **Custom** - You set the weight of the department. Click the **Weight within rank** value of the department, enter the new value, and click **APPLY**.
4. Set the **Max GPU allocation** of the department. This is the upper limit of GPUs that the department can consume from this node pool, combining assigned quota and over-quota. The **Max GPU allocation** of a department must be equal to or above its **Guaranteed GPUs**. The column is shown only when **Max GPU allocation** is turned on in the **ADVANCED SETTINGS** of the node pool. When it is off, the maximum is unlimited. To set a limit:
   * Click the **Max GPU allocation** value of the department
   * Enter the maximum number of GPUs
   * Click **APPLY**
5. Click **SAVE** to save the changes of the selected node pool. When the department has only one node pool, click **SAVE & CONTINUE**.

#### Simulating Workload Demand

Turn on **Simulate workload demand** in the **Result** column to preview how the GPUs would be divided. Hover over the result bar of a department to see:

* **Guaranteed GPU allocation** - The Guaranteed GPUs of the department. Shown in **Guaranteed quota** mode.
* **Weight within rank** - The weight of the department as a percentage of the total weight in its rank. In **Proportional** mode, the field is **Weight**.
* **Max GPU allocation** - The maximum number of GPUs that the department can use. Shown when the **Max GPU allocation** toggle is on.
* **Expected guaranteed GPU allocation** - The GPUs of its quota that the department would receive. Shown in **Guaranteed quota** mode.
* **Expected over-quota GPU allocation** - The GPUs that the department would receive above its quota. In **Proportional** and **Ranked** modes, this is **Expected GPU allocation**.
* **Unmet GPU demand** - The part of the simulated demand that the department would not receive.
* **Simulated real-time GPU demand** - The demand that the simulation uses for the department. By default, it is half of the GPUs of the node pool. To change it, drag the demand. The toggle is turned off when the node pool has no GPUs.

The simulation does not use the real-time demand of your running workloads. It does not reflect the GPUs that other departments are using now, or the GPUs that departments with a higher rank currently ask for. Instead, each department asks for the simulated demand, which is half of the GPUs of the node pool by default, or the value that you drag.

### CPU Allocation

Assign CPU resources (cores and memory) to the department and define the maximum CPU usage per node pool. This step is displayed only for node pools in **Guaranteed quota** mode that have **CPU quota** turned on in their **ADVANCED SETTINGS**.

1. Set the number of **CPU (Cores)** department can use in the selected node pool. By default, CPU cores are set to **Unlimited**, allowing the department to consume any available CPU resources in the node pool. Enter a **number**.
2.  Set the amount of **CPU memory** available to the department in the selected node pool. By default, CPU memory is set to **Unlimited**, allowing the department to consume any available CPU resources in the node pool. Enter a **number** and select a unit (**MB**, **MiB**, or **GB**)

    <Note><p><strong>Note</strong></p><ul><li>When assigning a department CPU quota that exceeds the node pool’s available CPUs, or setting the CPU quota to <strong>Unlimited</strong>, the system may display warnings, but the quota is not enforced. Actual CPU consumption is constrained by the physical capacity of the node pool or cluster, regardless of the assigned quota.</li><li>When <strong>CPU quota</strong> is turned off in the node pool, the CPU quotas of the department and its projects in that node pool are removed. Running workloads are not affected.</li></ul></Note>
3. These steps apply to the selected node pool. If multiple node pools are configured, repeat the process for each.
4. Click **SAVE & CONTINUE**

### Projects

In the **Projects** step, set how the GPUs of each node pool are divided between the projects of the department. The table and its settings depend on the scheduling mode of the node pool.

1. Select a node pool from the **Node pools** list.
2. The table lists the projects of the department in the node pool. To create a project without leaving the form, click **+NEW PROJECT**, and then:
   * Review the **Cluster**. It is the cluster of the department, and you cannot change it.
   * Enter a **name** for the project.
   * Enter a **description** for the project.
   * Select the **namespace** associated with the project. By default, the namespace is created from the project name. Alternatively, enter an existing namespace from the cluster. The namespace can be associated with only one project and cannot be one of the Kubernetes system default namespaces.
   * Set the project **administrators**. Project administrators can manage the project. Adding them here enables an access rule scoped to the project. Click **+ ADMINISTRATOR**, select a **subject** type and one or more subjects, and select a **role**. The default is **Project administrator**.
   * Click **CREATE PROJECT**. The project is created when you click **CREATE PROJECT**, even if you do not save the step. If the role assignments of the administrators fail, click **RETRY ROLE ASSIGNMENTS**.
3. Set the values in the table for each project, following the steps for the scheduling mode of the node pool: [Proportional](#proportional-mode-1), [Ranked](#ranked-mode-1), or [Guaranteed Quota](#guaranteed-quota-mode-1). To preview how the GPUs would be divided between the projects, turn on **Simulate workload demand**, as described in [Simulating Workload Demand](#simulating-workload-demand).
4. The steps for each scheduling mode apply to the selected node pool. If multiple node pools are configured, repeat them for each node pool.

#### Proportional Mode

In a **Proportional** node pool, projects have no guaranteed quota and no rank. The share of a project depends only on its weight relative to the weights of the other projects.

While you set the following, you can turn on **Simulate workload demand** to preview how the GPUs would be divided. For more details, see [Simulating Workload Demand](#simulating-workload-demand).

1. Set the **Weight** of the project. The weight determines the project's proportional share of the resources. A project with 0 guaranteed GPUs gets the minimum weight and receives resources only when others leave them unused. The weight is shown as a percentage of the total weight. Enter a whole number from 0 to 20:
   * Click the **Weight** value of the project
   * Enter the new value
   * Click **APPLY**
2. Set the **Max GPU allocation** of the project. This is the maximum number of GPUs that the project can use from this node pool. The column is shown only when **Max GPU allocation** is turned on in the **ADVANCED SETTINGS** of the node pool. When it is off, the maximum is unlimited. To set a limit:
   * Click the **Max GPU allocation** value of the project
   * Enter the maximum number of GPUs
   * Click **APPLY**
3. Click **SAVE** to save the changes of the selected node pool. When the department has only one node pool, click **SAVE & CONTINUE**.

#### Ranked Mode

In a **Ranked** node pool, higher-ranked projects receive GPU resources first. Remaining capacity goes to lower-ranked ones, in rank order, and projects in the same rank share the GPUs by weight. Projects have no guaranteed quota.

While you set the following, you can turn on **Simulate workload demand** to preview how the GPUs would be divided. For more details, see [Simulating Workload Demand](#simulating-workload-demand).

1. Rank projects in the order in which their workloads will be scheduled. The highest rank receives over-quota capacity first. Unused capacity flows down to the next rank, where it is distributed proportionally by weight within the rank. The table groups projects by rank, and by default all projects are in the **Medium low** rank. Select projects to move them to another rank:
   * Select one or more projects
   * Click **MOVE TO RANK**
   * Select the **Destination rank**
   * Click **MOVE \<n> PROJECTS** to confirm the change

   To learn more about ranks, see [The NVIDIA Run:ai Scheduler: concepts and principles](../../runai-scheduler/scheduling/concepts-and-principles.md#project-and-department-rank).
2. Set the **Weight within rank** of the project. The weight determines the project's proportional share of the over-quota resources within its rank. Unused capacity flows down to the next rank, where it is distributed by weight. A project with 0 guaranteed GPUs gets the minimum weight and receives resources only when higher ranks or other projects in its rank leave capacity unused. The weight is shown as a percentage of the total weight in the rank. Enter a whole number from 0 to 20:
   * Click the **Weight within rank** value of the project
   * Enter the new value
   * Click **APPLY**
3. Set the **Max GPU allocation** of the project. This is the maximum number of GPUs that the project can use from this node pool. The column is shown only when **Max GPU allocation** is turned on in the **ADVANCED SETTINGS** of the node pool. When it is off, the maximum is unlimited. To set a limit:
   * Click the **Max GPU allocation** value of the project
   * Enter the maximum number of GPUs
   * Click **APPLY**
4. Click **SAVE** to save the changes of the selected node pool. When the department has only one node pool, click **SAVE & CONTINUE**.

#### Guaranteed Quota Mode

In a **Guaranteed quota** node pool, each project has a guaranteed GPU quota. The project first receives its quota, up to the amount that its workloads request. Any unused quota is redistributed by rank and weight.

While you set the following, you can turn on **Simulate workload demand** to preview how the GPUs would be divided. For more details, see [Simulating Workload Demand](#simulating-workload-demand).

1. Set the **Guaranteed GPUs** of the project. These GPUs are guaranteed to the project and allocated before any sharing whenever its workloads request them. Cluster conditions such as fragmentation can occasionally prevent the full quota from being allocated. Across all projects, quota cannot exceed the department's quota:
   * Click the **Guaranteed GPUs** value of the project
   * Enter the new value
   * Click **APPLY**

   <Note>

   **Note**

   * When the total quota of all projects exceeds the department's quota, the form shows a warning above the table. Projects may not receive their full guaranteed quota.
   * When **Limit projects from exceeding department quota** is turned on in **General settings**, the form shows an error instead of a warning, and you cannot save a total above the department's quota.
   * When the department's quota is **Unlimited**, there is no limit on the quota of its projects.

   </Note>
2. Rank projects in the order in which their workloads will be scheduled. The highest rank receives over-quota capacity first. Unused capacity flows down to the next rank, where it is distributed proportionally by weight within the rank. Select projects to move them to another rank:
   * Select one or more projects
   * Click **MOVE TO RANK**
   * Select the **Destination rank**
   * Click **MOVE \<n> PROJECTS** to confirm the change

   To learn more about ranks, see [The NVIDIA Run:ai Scheduler: concepts and principles](../../runai-scheduler/scheduling/concepts-and-principles.md#project-and-department-rank).
3. Review the **Weight within rank** of the project. The weight determines the project's proportional share of the over-quota resources within its rank. Unused capacity flows down to the next rank, where it is distributed by weight. A project with 0 guaranteed GPUs gets the minimum weight and receives resources only when higher ranks or other projects in its rank leave capacity unused. The weight is shown as a percentage of the total weight in the rank. How the weight is set depends on the **Weight within rank** setting of the node pool, which you can view in **ADVANCED SETTINGS**:
   * **Automatic** - The weight is calculated from the **Guaranteed GPUs** of the project, and you cannot change it.
   * **Custom** - You set the weight of the project. Click the **Weight within rank** value of the project, enter the new value, and click **APPLY**.
4. Set the **Max GPU allocation** of the project. This is the upper limit of GPUs that the project can consume from this node pool, combining assigned quota and over-quota. The **Max GPU allocation** of a project must be equal to or above its **Guaranteed GPUs**. The column is shown only when **Max GPU allocation** is turned on in the **ADVANCED SETTINGS** of the node pool. When it is off, the maximum is unlimited. To set a limit:
   * Click the **Max GPU allocation** value of the project
   * Enter the maximum number of GPUs
   * Click **APPLY**
5. Click **SAVE** to save the changes of the selected node pool. When the department has only one node pool, click **SAVE & CONTINUE**.

### Scheduling Rules

Scheduling rules control how compute resources are used by workloads. The restrict either the resources (nodes) on which workloads can run or the duration of the run time. Scheduling rules are set for departments and apply to specific workload types. See [Scheduling rules](../../policies/scheduling-rules.md) for more details.

1. Click **+RULE**
2. Select a rule type from the dropdown:
   1. **+ Idle GPU timeout** - Limit the duration of a workload whose GPU is idle
   2. **+ Workload time limit** - Set a time limit for workspaces regardless of their activity (e.g., stop the workspace after 1 day of work)
   3. **+ Node type (Affinity**) - Limit workloads to run on specific node types
3. For each rule, select the **workload type(s)** to which the rule applies and configure the rule parameters
4. Click **SAVE & CONTINUE**

Once scheduling rules are set for a department, all matching workloads associated with the department have the restrictions applied to them, as defined, when the workload is submitted. New scheduling rules added to a department are not applied over previously created workloads associated with that department.

<Note>

**Note**

Setting scheduling rules in a department enforces the rules on all associated projects.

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

## Editing a Department

1. Select the department you want to edit
2. Click **EDIT**
3. From the dropdown menu, select the form you want to modify: **Description**, **GPU allocation**, **CPU allocation**, **Projects**, **Scheduling rules**, or **Access rules**
4. Update the settings and save them:
   * In the **Description** form, click **SAVE & CLOSE** to save and close the form, or **SAVE & CONTINUE** to save and move to the next form.
   * In the **GPU allocation**, **CPU allocation**, and **Projects** forms, click **SAVE** to save the changes of the selected node pool. When the department has only one node pool, click **SAVE & CLOSE** or **SAVE & CONTINUE**.
   * In the **Scheduling rules** form, click **SAVE & CONTINUE**.
   * In the **Access rules** form, rules are saved as you add them, and you click **CLOSE** when you finish.

<Note>

**Note**

When editing a department:

* You can navigate directly to a specific form without completing the full department creation flow again.
* Changes apply only to the selected form; previously configured settings in other forms remain unchanged.
* If you leave a form that has unsaved changes, you are asked to save or discard them.
* In the **Description** form, only the description and administrators can be changed. The cluster and name cannot be modified after the department is created.
* The **CPU allocation** form is available only when at least one node pool has **CPU quota** turned on.

</Note>

## Viewing a Department’s Policy

To view the policy of a department:

1. Select the department for which you want to view its [policies](../../policies/native-workload-policies.md). This option is only active if the department has defined policies in place.
2. Click **VIEW POLICY** and select the workload type for which you want to view the policies
3. In the Policy form, view the workload rules that are enforcing your department for the selected workload type as well as the defaults:
   * **Parameter** - The workload submission parameter that Rule and Default is applied on
   * **Type (applicable for data sources only)** - The data source type (Git, S3, nfs, pvc etc.)
   * **Default** - The default value of the Parameter
   * **Rule** - Set up constraints on workload policy fields
   * **Source** - The origin of the applied policy (cluster, department or project)

<Note>

**Note**

* The policy affecting the department consists of rules and defaults. Some of these rules and defaults may be derived from the policies of a parent cluster (source). You can see the source of each rule in the policy form.
* A policy set for a department affects all subordinated projects and their workloads, according to the policy workload type.

</Note>

## Deleting a Department

1. Select the department you want to delete
2. Click **DELETE**
3. On the dialog, click **DELETE** to confirm the deletion

<Note>

**Note**

Deleting a department permanently deletes its subordinated projects, any assets created in the scope of this department, and any of its subordinated projects such as compute resources, environments, data sources, templates, and credentials. However, workloads running within the department’s subordinated projects, or the policies defined for this department or its subordinated projects - remain intact and running.

</Note>

## Using CLI

To view the available actions on departments, see the department [CLI v2 reference](../../../reference/cli/runai/runai_department.md).

## Using API

To view the available actions, go to the [Departments](api:main-api:GET/api/v1/org-unit/departments) API reference.


## Using MCP

The NVIDIA Run:ai MCP server exposes [Resources and Organization](../../../agents/tools-reference.md#resources-and-organization) tools to manage departments via natural language:

* `list_departments` - list departments by name or count
* `list_department_resources` - see a department's configured GPU, CPU, and memory quota per node pool
* `get_org_unit_metrics` - track a department's GPU, CPU, and memory allocation and utilization over time
* `manage_org_unit` - create, update, or delete a department, including quota per node pool

See [AI Agents](../../../agents/overview.md) for setup.
