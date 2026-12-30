# Workflows

This guide describes how to submit a workflow to NVIDIA Run:ai, and how to monitor, cancel, and delete it.

<Note>

**Note**

Workflows are supported via API and CLI.

</Note>

## Before You Start

* Make sure that Argo Workflows is installed and configured on the cluster. For the installation steps and the settings that workflows require, see [Workflows](../installation-and-configuration/installation/install-using-helm/prerequisites-and-features.md#workflows) in the manual Helm installation guide.
* Make sure that you have a [project](../platform-management/aiinitiatives/organization/projects.md) and a role that includes the **Workflow edit** permission set.
* Obtain an access token. See [API authentication](../rest-api/how-to-authenticate-to-the-api.md).

## Workflow Specification

The following table describes the main fields of a workflow request. For the full list of fields, see the [Create a workflow](api:main-api:POST/api/v1/workflows) reference.

| Field | Description |
| ----- | ----------- |
| `name` | The name of the workflow. Set `useGivenNameAsPrefix` to `true` to have NVIDIA Run:ai add a random suffix to the name. |
| `projectId`, `clusterId` | The project and the cluster to submit the workflow to. |
| `spec.groups[]` | The groups of the workflow. Each group has a `name`, a list of `tasks`, and optional `dependsOn`, `leader`, `synchronizedStart`, `groupPort`, and `nodePools` fields. A group name must be unique in the workflow, begin with a letter, and end with a letter or a digit. The `leader` is the name of the main task of the group. When the leader ends, the group ends with the result of the leader, and the other tasks of the group are stopped. Without a leader, the group ends when all its tasks have ended. |
| `spec.groups[].synchronizedStart` | Makes all the tasks of the group start their commands at the same moment, once all of them are ready. It has `enabled` (the default is `false`) and `timeoutSeconds`, the number of seconds that each task waits for the other tasks of the group (the default is `600`). |
| `spec.groups[].groupPort` | The port on which the tasks of the group reach each other, to start their commands at the same moment, and, in a group without a leader, to stop the other tasks of the group when one of them is retried. Use a port that the tasks of the group do not use. The range is 1 to 65535, and the default is `9900`. |
| `spec.groups[].dependsOn` | The names of the groups that must finish successfully before this group starts. If one of them fails, this group does not start. |
| `spec.groups[].tasks[]` | The tasks of the group. A task has an `image`, and optional `command`, `name`, `args`, `environmentVariables`, `labels`, `annotations`, `imagePullSecrets`, `probes`, `retry`, `successExitCodes`, `security`, `storage`, and `storageRef` fields. A task name can be omitted in a group with a single task, and the task then takes the name of the group. When you omit the `command`, the task runs the default command of its image (the `ENTRYPOINT` and `CMD` that the image defines). Omitting the `command` is supported for images in public registries. For a private image, set the `command`. A `command` that is set but empty or malformed is rejected. For `retry` and `successExitCodes`, see [Retries and exit codes](#retries-and-exit-codes). |
| `spec.compute[]` | Reusable compute profiles, such as CPU, memory, and GPU requests. A task references a profile with `computeRef`. |
| `spec.placement[]` | Reusable placement profiles, such as required node affinity and tolerations. A task references a profile with `placementRef`. |
| `spec.storage` | Storage definitions that tasks reference with `storageRef`. For passing files between tasks, see [Data inputs and outputs](#data-inputs-and-outputs). |

### Default Values

If you do not set the following fields, NVIDIA Run:ai applies these default values:

| Field | Default |
| ----- | ------- |
| `spec.category` | `Deploy` |
| `spec.nodePools` | `default` |
| `spec.preemptibility` | `non-preemptible` |
| `spec.priorityClass` | `very-high` |

The category, priority class, and preemptibility defaults are those of the `Workflow` workload type. See [Workload types and defaults](../workloads-in-nvidia-run-ai/workload-types/supported-workload-types.md#workload-types-and-defaults).

## Submit a Workflow

Copy the following command to your terminal. The example submits a workflow with two groups. The `prepare` group runs two tasks in parallel, and the `train` group starts after `prepare` succeeds. Make sure to update the following parameters. For more details, see the [Create a workflow](api:main-api:POST/api/v1/workflows) API:

* `<COMPANY-URL>` - The link to the NVIDIA Run:ai user interface.
* `<TOKEN>` - The API access token. See [API authentication](../rest-api/how-to-authenticate-to-the-api.md).
* `<PROJECT-ID>` - The ID of the project to submit the workflow to. Retrieve it via the [Get projects](api:main-api:GET/api/v1/org-unit/projects) API.
* `<CLUSTER-UUID>` - The unique identifier of the cluster. Retrieve it via the [Get clusters](api:main-api:GET/api/v1/clusters) API.

```bash
curl -L 'https://<COMPANY-URL>/api/v1/workflows' \
  -H 'Content-Type: application/json' \
  -H 'Authorization: Bearer <TOKEN>' \
  -d '{
    "name": "data-and-train",
    "projectId": "<PROJECT-ID>",
    "clusterId": "<CLUSTER-UUID>",
    "spec": {
      "compute": [
        {
          "name": "small",
          "cpuCoreRequest": 0.1,
          "cpuMemoryRequest": "100M"
        }
      ],
      "groups": [
        {
          "name": "prepare",
          "tasks": [
            {
              "name": "fetch",
              "image": "busybox:1.36",
              "command": "sh",
              "args": "-c \"echo fetch; sleep 20\"",
              "computeRef": "small"
            },
            {
              "name": "clean",
              "image": "busybox:1.36",
              "command": "sh",
              "args": "-c \"echo clean; sleep 20\"",
              "computeRef": "small"
            }
          ]
        },
        {
          "name": "train",
          "dependsOn": ["prepare"],
          "tasks": [
            {
              "image": "busybox:1.36",
              "command": "sh",
              "args": "-c \"echo train; sleep 15\"",
              "computeRef": "small"
            }
          ]
        }
      ]
    }
  }'
```

To pass files between tasks, or to retry tasks, add the optional settings that are described in [Data inputs and outputs](#data-inputs-and-outputs) and [Retries and exit codes](#retries-and-exit-codes).

### Validation

NVIDIA Run:ai validates the request when it receives it, and rejects a request that is not valid with a `400` error that names the group and task. For example:

| Problem | Error message |
| ------- | ------------- |
| Groups depend on each other | `dependsOn: the groups depend on each other in a cycle: a -> b -> a` |
| A task references a profile that does not exist | `group 'a', task 'a': computeRef: compute 'nope' doesn't exist` |

## Data Inputs and Outputs

Tasks of a workflow run in separate containers, possibly on different nodes, and the files of a container are lost when it ends. To pass files from one task to a later task, define a storage for the workflow. A task writes its output files to the storage, and later tasks read them, without any copy scripts in your commands.

In this release, the storage is an S3 bucket.

### How It Works

1. Define the bucket once in the workflow's `spec.storage.s3`.
2. In the task that produces files, add a `storageRef` with an `output.mountPath`. When the task ends, NVIDIA Run:ai copies the files in this folder to the bucket.
3. In a task of a later group, add a `storageRef` with `inputs`. Each input names the `group` and `task` whose output to read, or a `directory` in the bucket (see [Read a directory from the bucket](#read-a-directory-from-the-bucket)), and a `mountPath` where the files appear in the container. The files are available before the command of the task starts.

A group that reads the output of another group must depend on the producing group, directly or indirectly, through `dependsOn`.

### Storage Fields

| Field | Description |
| ----- | ----------- |
| `spec.storage.s3[].name` | The name of the storage. A task references it in `storageRef`. |
| `spec.storage.s3[].bucket` | The name of the bucket. The bucket must exist. |
| `spec.storage.s3[].url` | The URL of the S3 service. The default is the Amazon AWS S3 service. |
| `spec.storage.s3[].accessKeySecret` | The name of a Kubernetes Secret in the namespace of the project, which holds the credentials of the bucket. By default, the Secret keys are `AccessKeyId` and `SecretKey`. Change the keys with `secretKeyOfAccessKeyId` and `secretKeyOfSecretKey`. The credentials are never part of the workflow request. |
| `storageRef[].name` | The name of the storage in `spec.storage.s3`. |
| `storageRef[].type` | The type of the storage. The only value is `s3`. |
| `storageRef[].output.mountPath` | The folder in the container of the task where the task writes its output files. |
| `storageRef[].inputs[].group` | The group of the task whose output to read. Set either `group` or `directory`, and not both. |
| `storageRef[].inputs[].task` | The task whose output to read. You can omit it when the group has a single task. |
| `storageRef[].inputs[].directory` | A directory in the bucket to read, instead of the output of a task. You cannot set it together with `group` or `task`. See [Read a directory from the bucket](#read-a-directory-from-the-bucket). |
| `storageRef[].inputs[].mountPath` | The folder in the container where the files appear. |

A `mountPath` cannot be directly under `/`. For example, use `/mnt/in` and not `/in`.

### Where Output Files Are Stored

When the task ends, its files are copied to the following location in the bucket:

```
<namespace>/<workflow>/<group>/<task>/0/
```

The namespace is the namespace of the project. Every attempt of a task copies its files to the same location, so a later attempt overwrites the files of an earlier one.

### Read a Directory from the Bucket

A task can also read a directory that already exists in the bucket, such as a dataset, or the output of a task of an earlier workflow. In the input, set `directory` instead of `group` and `task`:

```json
"inputs": [
  { "directory": "datasets/robots", "mountPath": "/mnt/in/robots" }
]
```

* The `directory` is a path from the root of the bucket. It cannot be the root itself, and you cannot set it together with `group` or `task`. To read the output of a task of an earlier workflow, use its location, `<namespace>/<workflow>/<group>/<task>/0`. See [Where output files are stored](#where-output-files-are-stored).
* Only a directory can be read, not a single file.
* The task fails before it starts if the directory does not exist.

### Storage Example

The following workflow defines a bucket and two groups. The `prepare` group writes a file, and the `train` group reads it:

```json
{
  "name": "data-and-train",
  "projectId": "<PROJECT-ID>",
  "clusterId": "<CLUSTER-UUID>",
  "spec": {
    "compute": [
      { "name": "small", "cpuCoreRequest": 0.1, "cpuMemoryRequest": "100M" }
    ],
    "storage": {
      "s3": [
        {
          "name": "store",
          "bucket": "my-bucket",
          "url": "https://s3.example.com",
          "accessKeySecret": "my-bucket-credentials"
        }
      ]
    },
    "groups": [
      {
        "name": "prepare",
        "tasks": [
          {
            "name": "fetch",
            "image": "busybox:1.36",
            "command": "sh",
            "args": "-c \"echo data > /mnt/out/data.txt\"",
            "computeRef": "small",
            "storageRef": [
              { "name": "store", "type": "s3", "output": { "mountPath": "/mnt/out" } }
            ]
          }
        ]
      },
      {
        "name": "train",
        "dependsOn": ["prepare"],
        "tasks": [
          {
            "image": "busybox:1.36",
            "command": "sh",
            "args": "-c \"cat /mnt/in/data.txt\"",
            "computeRef": "small",
            "storageRef": [
              {
                "name": "store",
                "type": "s3",
                "inputs": [
                  { "group": "prepare", "task": "fetch", "mountPath": "/mnt/in" }
                ]
              }
            ]
          }
        ]
      }
    ]
  }
}
```

### When a Task Fails

* If the command of a producing task ends with an error, its output files are still copied to the bucket. The workflow fails, and the groups that depend on the group do not start.
* If the files cannot be copied, for example because the bucket does not exist, the task fails even when its command ended successfully.

## Retries and Exit Codes

An exit code is the number that the command of a task returns when it ends. The program that the command runs decides which number it returns, for example `0` when it finishes successfully.

By default, a task succeeds when its command exits with `0` and fails with any other exit code, and you do not need to set anything for this. To change this, add `successExitCodes` and `retry` to the task in the workflow request, for example to treat another exit code as success, or to run a task again when it failed for a reason that is expected to pass, such as a transient error.

### How an Exit Code Is Handled

| Exit code | Result |
| --------- | ------ |
| `0` | The task succeeds. |
| In `successExitCodes` | The task succeeds. |
| In `retry.onExitCodes` | The task is retried, up to `retry.limit` times. When the limit is reached, the task fails. |
| Any other exit code | The task fails and is not retried. |

When a task fails, the groups that depend on its group do not start.

Each exit code has a single meaning. NVIDIA Run:ai rejects a request when `retry.onExitCodes` includes `0`, or when a range in `retry.onExitCodes` overlaps a range in `successExitCodes`.

### Retry Fields

Set the following fields on a task:

| Field | Description |
| ----- | ----------- |
| `successExitCodes` | Ranges of exit codes that end the task as succeeded, in addition to `0`. |
| `retry.limit` | The maximum number of retries. The default is `0`, which means that the task is not retried, and fails on its first failure or preemption. |
| `retry.onExitCodes` | Ranges of exit codes that retry the task. |

An exit code range has a `from` and a `to`, and includes both ends. For example, `{"from": 42, "to": 42}` is the single exit code `42`. A task can have up to 256 ranges in each list.

### When a Task Is Retried

A task that is alone in its group is retried in the following cases, until `retry.limit` is reached:

* The task ends with an exit code in `retry.onExitCodes`.
* The task is preempted by the scheduler. If the eviction condition is not enabled in the scheduler, the preempted task is shown as `Failed` instead of `Preempted`, and it is retried in the same way.
* The pod of the task is lost because of an infrastructure error, such as a lost node.

A task that is not configured with `retry`, or that has a `retry.limit` of `0`, is not retried in any of these cases. The only automatic recovery is for a pod that the kubelet evicts before its main container starts. Argo Workflows creates this pod again, if `failedPodRestart` is enabled. See [Workflows](../installation-and-configuration/installation/install-using-helm/prerequisites-and-features.md#workflows).

Each retry runs as a new attempt in a new pod. Each attempt is listed as a separate `Task` workload, and its name ends with the attempt number in parentheses, starting from 0. See [Monitor a workflow](#monitor-a-workflow). For tasks in a group of several tasks, see [Limitations](#limitations).

### Retry Example

The following task is retried up to 2 times when it exits with `42`, and succeeds when it exits with `3`:

```json
{
  "name": "train",
  "image": "<IMAGE>",
  "command": "<COMMAND>",
  "computeRef": "gpu",
  "successExitCodes": [
    { "from": 3, "to": 3 }
  ],
  "retry": {
    "limit": 2,
    "onExitCodes": [
      { "from": 42, "to": 42 }
    ]
  }
}
```

If the task exits with `42` every time, it runs 3 times, as `<workflow>.train(0)`, `<workflow>.train(1)`, and `<workflow>.train(2)`. All 3 attempts end as failed, the task fails, and the groups that depend on it do not start. If the task exits with `7`, it runs once, and fails without a retry.

### Limitations

* **A task alone in its group** - Each retry is a new attempt in a new pod, as described in [When a task is retried](#when-a-task-is-retried).
* **A group of several tasks without a leader** - A retry of any task restarts the whole group, in new pods. The group restarts up to the sum of the `retry.limit` values of its tasks, whichever task is retried.
* **A group with a leader** - A retry of the leader restarts the whole group, in new pods. Each of the other tasks can also have a retry, but its retry works differently. When its command exits with a code in `retry.onExitCodes`, NVIDIA Run:ai runs the command again in the same container, up to `retry.limit` times. The task keeps its pod, so a retry is not listed as a new `Task` workload, and the task is not retried when it is preempted or its pod is lost. The group ends with the result of the leader, whatever the results of the other tasks.

## Monitor a Workflow

You can monitor a workflow in the Workloads list, and in more detail with the workflow progress. With the CLI, use [runai workflow list](../reference/cli/runai/runai_workflow_list.md) to list workflows, and [runai workflow describe](../reference/cli/runai/runai_workflow_describe.md) to see the groups, attempts, and tasks of a workflow in a single tree, with their status, duration, and messages.

### Workloads List

After you submit a workflow, it appears in the [Workloads](../workloads-in-nvidia-run-ai/workloads.md) list with the type `Workflow`. Each task also appears as its own workload with the type `Task`. A `Task` workload represents the pod of one task attempt, so it has its own status, resources, and node, and it stays listed after its pod is deleted, until the workflow is deleted.

A task workload is named `<workflow>.<group>.<task>`. In a group with a single task, the name is `<workflow>.<group>`. If you configure `retry` for a task, the name ends with the attempt in parentheses, starting from 0, for example `data-and-train.prepare(0)`.

For the example above, the list contains `data-and-train`, `data-and-train.prepare.fetch`, `data-and-train.prepare.clean`, and `data-and-train.train`.

Task workloads take the category, priority, and preemptibility of the workflow. A task whose pod was evicted by the scheduler shows the reason of the eviction in its message.

To retrieve a workflow with the API, use [Get workflow data](api:main-api:GET/api/v1/workflows/{workloadId}) with the `workloadId` that the submission returned.

### Workflow Progress

The workflow progress shows the status of each group of a workflow, of each attempt of a group, and of each task of an attempt. Use it to see where a workflow is, which group is waiting for another, and why a task ended.

To retrieve the progress, use the [Get workflow progress](api:main-api:GET/api/v1/workflows/{workloadId}/progress) API with the `workloadId` that the submission returned:

```bash
curl -L 'https://<COMPANY-URL>/api/v1/workflows/<WORKLOAD-ID>/progress' \
  -H 'Authorization: Bearer <TOKEN>'
```

The groups that did not start yet, and their tasks, are listed with the status `NotStarted`, so the response shows the whole workflow from the moment you submit it. The response is paged. Use `limit` (default 50, maximum 500) and `offset`. When there are more entries, the response includes `next`, the offset of the next page.

#### Entries

Each entry in the response is one of the following types:

| Type | Description |
| ---- | ----------- |
| `group` | A group of the workflow. It has the status of the group as a whole. |
| `attempt` | One attempt of a group. A group has an attempt for each time that it ran. |
| `task` | A task in an attempt. |

The `path` of an entry identifies it:

| Entry | Path | Example |
| ----- | ---- | ------- |
| Group | The name of the group | `train` |
| Attempt | The group name, and the attempt number in parentheses. The first attempt is `1`. | `train(1)` |
| Task | The path of its attempt, a dot, and the task name | `train(1).train` |
| Task that did not start | The group name, a dot, and the task name | `train.train` |

The following fields describe an entry:

| Field | Description |
| ----- | ----------- |
| `status` | The status of the entry. See [Statuses](#statuses). |
| `message` | The reason for the status, if there is one. |
| `parentPath` | The path of the group of an attempt, or of the attempt of a task. |
| `dependsOn` | For a group, the names of the groups that it depends on. |
| `attempt` | The attempt number. Only attempts have it. |
| `startedAt`, `finishedAt` | The time that the entry started and ended. |
| `podId` | For a task, the ID of its pod. It is also the ID of the `Task` workload of the attempt in the Workloads list. |
| `nodeName` | For a task, the node that its pod runs on. |
| `exitCode` | For a task, the exit code of its command. |
| `action` | For a task, what its exit code asked for: `COMPLETE`, `RESCHEDULE`, or `FAIL`. See [Retries and exit codes](#retries-and-exit-codes). |

Attempt numbers in the progress start at `1`, while the name of a `Task` workload of a task with `retry` counts attempts from `0`. For example, `train(1)` in the progress is the workload `<workflow>.train(0)`.

#### Statuses

| Status | Description |
| ------ | ----------- |
| `NotStarted` | The group or task did not start yet. |
| `Pending` | The entry was created and is waiting for resources, or for its pods to start. |
| `Running` | The entry is running. |
| `Completed` | The entry ended successfully. |
| `Failed` | The entry ended with a failure. |
| `Omitted` | The group does not run because a group that it depends on failed. An omitted group has no task entries. |
| `Preempted` | The scheduler evicted the pod of the entry, for example to run a workload with a higher priority. The `message` gives the reason. |
| `Stopped` | The entry ended because the workflow was canceled, and not because it failed on its own. The `message` is `Stopped when the workflow was canceled.` A task that had not started when the workflow was canceled stays `NotStarted`. |

A `Preempted` status requires the scheduler to mark the pods that it evicts. If it does not, such an entry shows `Failed`. For the setting, see [Workflows](../installation-and-configuration/installation/install-using-helm/prerequisites-and-features.md#workflows) in the manual Helm installation guide.

#### Progress Example

The `train` group of a workflow has a task that ends with the exit code `42`, and is configured to retry on that exit code with a limit of 1. After both attempts fail, the progress contains the following entries for the group:

| Path | Type | Status | Message |
| ---- | ---- | ------ | ------- |
| `train` | group | `Failed` | No more retries left |
| `train(1)` | attempt | `Failed` | Rescheduled: the command exited with code 42. |
| `train(1).train` | task | `Failed` | Rescheduled: the command exited with code 42. |
| `train(2)` | attempt | `Failed` | Rescheduled: the command exited with code 42. |
| `train(2).train` | task | `Failed` | Rescheduled: the command exited with code 42. |

The group that depends on `train` has the status `Omitted`. The task entry of the first attempt looks as follows:

```json
{
  "path": "train(1).train",
  "type": "task",
  "name": "train",
  "parentPath": "train(1)",
  "status": "Failed",
  "message": "Rescheduled: the command exited with code 42.",
  "startedAt": "2026-12-21T09:53:05Z",
  "finishedAt": "2026-12-21T09:53:24Z",
  "podId": "fbdecf74-0aac-4cd8-900c-e787edd2da0b",
  "nodeName": "<NODE-NAME>",
  "exitCode": 42,
  "action": "RESCHEDULE"
}
```

## Cancel a Workflow

To cancel a running workflow, use the [Set the run state of a workflow](api:main-api:PATCH/api/v1/workflows/{workloadId}/runState) API with the `workloadId` that the submission returned. Canceling a workflow terminates its tasks and keeps the workflow and its history in the Workloads list. You can cancel a workflow at any time, also while it is still being created.

Make sure to update the following parameters:

* `<COMPANY-URL>` - The link to the NVIDIA Run:ai user interface.
* `<TOKEN>` - The API access token. See [API authentication](../rest-api/how-to-authenticate-to-the-api.md).
* `<WORKLOAD-ID>` - The `workloadId` that the submission returned.

```bash
curl -L -X PATCH 'https://<COMPANY-URL>/api/v1/workflows/<WORKLOAD-ID>/runState' \
  -H 'Content-Type: application/json' \
  -H 'Authorization: Bearer <TOKEN>' \
  -d '{
    "value": "cancel"
  }'
```

The API accepts the request with the status `202`, and the workflow ends asynchronously.

To cancel several workflows in one request, use [Workflow batch operations](api:main-api:POST/api/v1/workflows/batch) with the `ids` of up to 100 workflows and `"action": "cancel"`. NVIDIA Run:ai checks each workflow independently, so a workflow that cannot be canceled does not prevent the others from being canceled, and the response gives a result for each workflow.

You can also cancel a workflow with **Stop** on the Workloads page in the NVIDIA Run:ai user interface.

<Note>
A canceled workflow cannot be resumed. To run it again, [submit](#submit-a-workflow) a new workflow. To remove a canceled workflow, see [Delete a workflow](#delete-a-workflow).
</Note>

The API cancels only workflows that were submitted through the workflows API. It requires the **Workflow edit** permission set on the project of the workflow.

## Delete a Workflow

To delete a workflow, use [Delete a workflow](api:main-api:DELETE/api/v1/workflows/{workloadId}) with the `workloadId` that the submission returned. NVIDIA Run:ai removes the Argo Workflow and the resources that it created for the workflow. You can also delete a workflow from the [Workloads](../workloads-in-nvidia-run-ai/workloads.md) list in the NVIDIA Run:ai user interface.
