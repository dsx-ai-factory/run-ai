# NVIDIA Dynamo Disaggregated Inference Deployment

This tutorial demonstrates how to run a multi-node, [disaggregated](https://docs.nvidia.com/dynamo/design-docs/disaggregated-serving) inference workload using the RedHatAI/Llama-3.3-70B-Instruct-FP8-dynamic model with [NVIDIA Dynamo](https://docs.nvidia.com/dynamo/getting-started/quickstart), vLLM, and [NVIDIA Grove](https://developer.nvidia.com/grove) on the NVIDIA Run:ai platform. You can use this workflow as a reference and adapt it for your own models, container images, and hardware configurations.

<Note>

**Note**

Verify the specific version of Dynamo is supported on your target hardware according to the [Dynamo support matrix](https://docs.nvidia.com/dynamo/dev/resources/support-matrix).

</Note>

In this tutorial, you will learn how to:

* Set up environment prerequisites for Dynamo-based inference workload
* Create a user access key for API integrations with NVIDIA Run:ai
* Submit and run a multi-node inference workload through the NVIDIA Run:ai user interface, API, or CLI
* Access the inference endpoint to send requests

## Prerequisites

### Cluster Prerequisites

Ensure that the NVIDIA Dynamo platform is installed in the cluster. This includes the required Custom Resource Definitions (CRDs) and Dynamo platform components.

The following steps must be performed by your administrator.

1.  Set environment variables:

    ```bash
    export NAMESPACE=dynamo-system
    export RELEASE_VERSION=1.6.2
    ```
2.  Install the Dynamo platform:

    ```bash
    helm fetch https://helm.ngc.nvidia.com/nvidia/ai-dynamo/charts/dynamo-platform-${RELEASE_VERSION}.tgz
    helm install dynamo-platform dynamo-platform-${RELEASE_VERSION}.tgz \
      --namespace ${NAMESPACE} \
      --create-namespace \
      --set global.grove.install=true \
      --set global.kai-scheduler.enabled=true
    ```

This tutorial uses Dynamo 1.6.2 and `nvidia.com/v1beta1`. NVIDIA Run:ai also supports `nvidia.com/v1alpha1` while the installed operator serves it. Check the available API versions:

```bash
kubectl get crd dynamographdeployments.nvidia.com \
  -o jsonpath='{.spec.versions[?(@.served==true)].name}'
```

When migrating from v1alpha1, update the manifest structure, including `services` to `components` and `extraPodSpec` to `podTemplate`, as shown below. Changing only `apiVersion` is not sufficient.

### NVIDIA Run:ai Prerequisites

Before you start, make sure the following requirements are met:

* Your administrator has:
  * Created a [project](../../platform-management/aiinitiatives/organization/projects.md) for you.
  * Enabled network topology-aware scheduling in the relevant [node pool](../../platform-management/aiinitiatives/resources/node-pools.md#adding-a-new-node-pool), allowing the NVIDIA Run:ai Scheduler to place distributed pods close to each other in the network for optimal performance. For more details, see [Accelerating workloads with network topology-aware scheduling](../../platform-management/aiinitiatives/resources/topology-aware-scheduling/README.md).
  * For GB200 NVL72 and Multi-Node NVLink (MNNVL) systems:
    * Enabled GB200 NVL72 and Multi-Node NVLink (MNNVL) support in the relevant [node pool](../../platform-management/aiinitiatives/resources/node-pools.md#adding-a-new-node-pool), ensuring that distributed workloads can leverage high-bandwidth interconnects and topology-aware scheduling. For more details, see [Using GB200 NVL72 and Multi-Node NVLink domains](../../platform-management/aiinitiatives/resources/using-gb200.md).
    * Enabled GPU network acceleration in the cluster configuration by setting the appropriate flag, `anyworkload-controller.GPUNetworkAccelerationEnabled=true`. For details on how to configure this value using Helm or `runaiconfig`, see [Advanced cluster configurations](../../installation-and-configuration/configuration/cluster-config.md).
* You have:
  * Access to the model if you are using a gated Hugging Face model that requires an `HF_TOKEN`. Generate a token from your [Hugging Face account](https://huggingface.co/) and provide it to the workload as an environment variable. The model used in this tutorial is not gated and does not require authentication.

## Step 1: Logging In

<Tabs>

<Tab title="UI">

Browse to the provided NVIDIA Run:ai user interface and log in with your credentials.

</Tab>

<Tab title="API">

To use the API, you will need to obtain a token as shown in [Creating a user access key](disaggregated-dynamo.md#step-2-creating-a-user-access-key).

</Tab>

<Tab title="CLI v2">

Run the below --help command to obtain the login options and log in according to your setup:

```sh
runai login --help
```

</Tab>

</Tabs>

## Step 2: Creating a User Access Key

<Note>

**Note**

This step is only required if you intend to follow the API steps in this tutorial.

</Note>

Access keys are used for API integrations with NVIDIA Run:ai. An access key contains a client ID and a client secret. With the client credentials, you can obtain a token and use it within subsequent API calls.

In the NVIDIA Run:ai user interface:

1. Click the user avatar at the top right corner, then select **Settings**
2. Click **+ACCESS KEY**
3. Enter the access key's **name** and click **CREATE**
4. Copy the **Client ID** and **Client secret** and store securely
5. Click **DONE**

To request an API access token, use the client credentials to get a token to access NVIDIA Run:ai using the [Tokens](api:main-api:POST/api/v2/token) API. For example:

```bash
# Replace <COMPANY_URL> with the NVIDIA Run:ai user interface hostname.
curl -X POST 'https://<COMPANY_URL>/api/v2/token' \
  --header 'Accept: */*' \
  --header 'Content-Type: application/x-www-form-urlencoded' \
  --data-urlencode 'grant_type=client_credentials' \
  --data-urlencode 'client_id=<CLIENT ID>' \
  --data-urlencode 'client_secret=<CLIENT SECRET>'
```

## Step 3: Creating a PVC Data Source

To reduce cold-start latency and cache model weights across runs, create a data source in the form of a Persistent Volume Claim (PVC). The PVC can be mounted to workloads and will persist after the workload completes, allowing any data it contains to be reused.

<Note>

**Note**

The first time a workload is launched using a new PVC, it will take longer to start as the storage gets provisioned only once the first claim to the PVC is made.

</Note>

<Tabs>

<Tab title="UI">

1. To create a PVC, go to Workload manager → Data sources.
2. Click +**NEW DATA SOURCE** and select **PVC** from the dropdown menu.
3. Within the new form, set the [scope](../../workloads-in-nvidia-run-ai/workload-assets/overview.md#asset-scope).

<Note>

**Important**

PVC data sources created at the cluster or department level do not replicate data across projects or namespaces. Each project or namespace will be provisioned as a separate PVC replica with different underlying PVs; therefore, the data in each PVC is not replicated.

</Note>

4. Enter a **name** for the data source. The name must be unique.
5. For the data options, select **New PVC** and the **storage class** that suits your needs:
   * To allow all nodes to read and write from/to the PVC, select **Read-write by many nodes** for the **access mode**.
   * Enter `2 TB` for the **claim size** to ensure we have plenty of capacity for future workloads
   * Select **Filesystem** (default) as the volume mode. The volume will be mounted as a filesystem, enabling the usage of directories and files.
   * Set the **Container path** to `/opt/models` which is where the PVC will be mounted inside containers.
6. Click **CREATE DATA SOURCE**

After creating the data source, wait for the PVC to be provisioned. The PVC claim name (which is displayed in the UI as the Kubernetes name) will appear in the Data sources grid once it’s ready. This claim name is the exact value that will be used for the `<pvc-claim-name>` when submitting the workload.

</Tab>

<Tab title="API">

Copy the following command to your terminal. Make sure to update the following parameters:

* `<COMPANY-URL>` - The link to the NVIDIA Run:ai user interface.
* `<TOKEN>` - The API access token obtained in [Step 2](disaggregated-dynamo.md#step-2-creating-a-user-access-key).

For all other parameters within the JSON body, refer to the [PVC](api:main-api:POST/api/v1/asset/datasource/pvc) API.

After creating the data source, wait for the PVC to be provisioned. Use the [List PVC asset](api:main-api:GET/api/v1/asset/datasource/pvc) API to retrieve the claim name. This claim name is the exact value that will be used for the `<pvc-claim-name>` when submitting the workload.

```bash
curl -L 'https://<COMPANY-URL>/api/v1/asset/datasource/pvc' \
  -H 'Content-Type: application/json' \
  -H 'Authorization: Bearer <TOKEN>' \
  -d '{
    "meta": {
      "name": "<pvc-name>",
      "scope": "<scope>"
    },
    "spec": {
      "path": "/opt/models",
      "existingPvc": false,
      "claimInfo": {
        "size": "2TB",
        "storageClass": "<my-storage-class>",
        "accessModes": {
          "readWriteMany": true
        },
        "volumeMode": "Filesystem"
      }
    }
  }'
```

</Tab>

</Tabs>

## Step 4: Creating the Workload

The configuration below submits a DynamoGraphDeployment that defines a disaggregated, multi-node inference pipeline composed of multiple Dynamo components, each responsible for a distinct stage of inference execution.

### How the Configuration Works

* Defines a Dynamo-based inference workload that is registered and managed by NVIDIA Run:ai.
* Uses vLLM as the backend framework for model execution.
* Deploys a single frontend service that exposes an HTTP endpoint for inference requests.
* Deploys two worker components:
  * `VllmPrefillWorker` for the prefill stage
  * `VllmDecodeWorker` for the decode stage
* Configures the workload as a disaggregated, multi-node deployment, where prefill and decode run as independent worker components and can be scheduled on different nodes.
* Each worker runs as one replica and requests 8 GPUs per replica, enabling parallel execution across stages.
* Configures shared memory (80 Gi) for each worker to support performance-sensitive inference execution.

For more details, see the [NVIDIA Dynamo documentation](https://docs.nvidia.com/dynamo/kubernetes-deployment/multinode/multinode-deployments).

### Submitting the Workload

<Tabs>

<Tab title="UI">

1. To create a workload, go to Workload manager → Workloads.
2. Click **+ NEW WORKLOAD** and select **Via YAML** from the dropdown.
3. In the YAML submission form, select the **cluster** where the workload will run.
4. Upload or paste your YAML manifest. To upload a file, click **UPLOAD YAML FILE** and choose your YAML. To **paste the YAML**, insert it directly into the editor. Before submitting, update the following fields in the manifest:
   * `<pvc-claim-name>` - The claim name associated with the PVC created in [Step 3](disaggregated-dynamo.md#step-3-creating-a-pvc-data-source).
   * `<your-hf-token>` - Required only for gated Hugging Face models. Generate a token from your [Hugging Face account](https://huggingface.co/) and provide it to the workload as an environment variable.

```yaml
apiVersion: nvidia.com/v1beta1
kind: DynamoGraphDeployment
metadata:
  name: llama3-70b-disagg-mn
spec:
  backendFramework: vllm
  components:
  - name: Frontend
    type: frontend
    replicas: 1
    podTemplate:
      spec:
        containers:
        - name: main
          image: nvcr.io/nvidia/ai-dynamo/vllm-runtime:1.6.2
          workingDir: /workspace/examples/backends/vllm
          env:
          - name: HF_HOME
            value: /opt/models
          - name: HF_TOKEN
            value: <your-hf-token>
          volumeMounts:
          - name: model-cache
            mountPath: /opt/models
        volumes:
        - name: model-cache
          persistentVolumeClaim:
            claimName: <pvc-claim-name>
  - name: VllmPrefillWorker
    type: prefill
    replicas: 1
    sharedMemorySize: 80Gi
    podTemplate:
      spec:
        containers:
        - name: main
          image: nvcr.io/nvidia/ai-dynamo/vllm-runtime:1.6.2
          command:
          - python3
          - -m
          - dynamo.vllm
          args:
          - --model
          - RedHatAI/Llama-3.3-70B-Instruct-FP8-dynamic
          - --served-model-name
          - RedHatAI/Llama-3.3-70B-Instruct-FP8-dynamic
          - --tensor-parallel-size
          - '8'
          - --data-parallel-size
          - '1'
          - --disable-log-requests
          - --gpu-memory-utilization
          - '0.95'
          - --no-enable-prefix-caching
          - --block-size
          - '128'
          - --disaggregation-mode
          - prefill
          - --kv-transfer-config
          - '{"kv_connector":"NixlConnector","kv_role":"kv_producer"}'
          workingDir: /workspace/examples/backends/vllm
          env:
          - name: HF_HOME
            value: /opt/models
          - name: HF_TOKEN
            value: <your-hf-token>
          resources:
            limits:
              nvidia.com/gpu: '8'
            requests:
              nvidia.com/gpu: '8'
          volumeMounts:
          - name: model-cache
            mountPath: /opt/models
        volumes:
        - name: model-cache
          persistentVolumeClaim:
            claimName: <pvc-claim-name>
  - name: VllmDecodeWorker
    type: decode
    replicas: 1
    sharedMemorySize: 80Gi
    podTemplate:
      spec:
        containers:
        - name: main
          image: nvcr.io/nvidia/ai-dynamo/vllm-runtime:1.6.2
          command:
          - python3
          - -m
          - dynamo.vllm
          args:
          - --model
          - RedHatAI/Llama-3.3-70B-Instruct-FP8-dynamic
          - --served-model-name
          - RedHatAI/Llama-3.3-70B-Instruct-FP8-dynamic
          - --tensor-parallel-size
          - '8'
          - --data-parallel-size
          - '1'
          - --disable-log-requests
          - --gpu-memory-utilization
          - '0.90'
          - --no-enable-prefix-caching
          - --block-size
          - '128'
          - --disaggregation-mode
          - decode
          - --kv-transfer-config
          - '{"kv_connector":"NixlConnector","kv_role":"kv_consumer"}'
          workingDir: /workspace/examples/backends/vllm
          env:
          - name: HF_HOME
            value: /opt/models
          - name: HF_TOKEN
            value: <your-hf-token>
          resources:
            limits:
              nvidia.com/gpu: '8'
            requests:
              nvidia.com/gpu: '8'
          volumeMounts:
          - name: model-cache
            mountPath: /opt/models
        volumes:
        - name: model-cache
          persistentVolumeClaim:
            claimName: <pvc-claim-name>
```

5. Select a **project**. If the `namespace` is not defined in the YAML, select a **project** from the submission form.
6. Set **Multi-Node NVLink (MNNVL) acceleration** to **Required**. The workload requires MNNVL-capable nodes for high-bandwidth, low-latency GPU communication. If no MNNVL-capable nodes are available, the workload will remain pending.
7. Click **CREATE WORKLOAD**

</Tab>

<Tab title="API">

Copy the following command to your terminal. Make sure to update the following parameters. For more details, see [Workload V2](api:main-api:POST/api/v2/workloads) API:

* `<COMPANY-URL>` - The link to the NVIDIA Run:ai user interface.
* `<TOKEN>` - The API access token obtained in [Step 2](disaggregated-dynamo.md#step-2-creating-a-user-access-key).
* `<PROJECT-ID>` - The ID of the Project the workload is running on. You can get the Project ID via the [Get Projects](api:main-api:GET/api/v1/org-unit/projects) API.
* `<pvc-claim-name>` - The claim name associated with the PVC created in [Step 3](disaggregated-dynamo.md#step-3-creating-a-pvc-data-source).
* `<your-hf-token>` - Required only for gated Hugging Face models. Generate a token from your [Hugging Face account](https://huggingface.co/) and provide it to the workload as an environment variable.

```bash
curl -L 'https://<COMPANY-URL>/api/v2/workloads' \
  -H 'Content-Type: application/json' \
  -H 'Authorization: Bearer <TOKEN>' \
  -d '{
  "metadata": {
    "name": "llama3-70b-disagg-mn",
    "projectId": "<PROJECT-ID>",
    "configuration": {
      "mnnvl": "Required"
    }
  },
  "manifest": {
    "apiVersion": "nvidia.com/v1beta1",
    "kind": "DynamoGraphDeployment",
    "metadata": {
      "name": "llama3-70b-disagg-mn"
    },
    "spec": {
      "backendFramework": "vllm",
      "components": [
        {
          "name": "Frontend",
          "type": "frontend",
          "replicas": 1,
          "podTemplate": {
            "spec": {
              "containers": [
                {
                  "name": "main",
                  "image": "nvcr.io/nvidia/ai-dynamo/vllm-runtime:1.6.2",
                  "workingDir": "/workspace/examples/backends/vllm",
                  "env": [
                    {
                      "name": "HF_HOME",
                      "value": "/opt/models"
                    },
                    {
                      "name": "HF_TOKEN",
                      "value": "<your-hf-token>"
                    }
                  ],
                  "volumeMounts": [
                    {
                      "name": "model-cache",
                      "mountPath": "/opt/models"
                    }
                  ]
                }
              ],
              "volumes": [
                {
                  "name": "model-cache",
                  "persistentVolumeClaim": {
                    "claimName": "<pvc-claim-name>"
                  }
                }
              ]
            }
          }
        },
        {
          "name": "VllmPrefillWorker",
          "type": "prefill",
          "replicas": 1,
          "sharedMemorySize": "80Gi",
          "podTemplate": {
            "spec": {
              "containers": [
                {
                  "name": "main",
                  "image": "nvcr.io/nvidia/ai-dynamo/vllm-runtime:1.6.2",
                  "command": [
                    "python3",
                    "-m",
                    "dynamo.vllm"
                  ],
                  "args": [
                    "--model",
                    "RedHatAI/Llama-3.3-70B-Instruct-FP8-dynamic",
                    "--served-model-name",
                    "RedHatAI/Llama-3.3-70B-Instruct-FP8-dynamic",
                    "--tensor-parallel-size",
                    "8",
                    "--data-parallel-size",
                    "1",
                    "--disable-log-requests",
                    "--gpu-memory-utilization",
                    "0.95",
                    "--no-enable-prefix-caching",
                    "--block-size",
                    "128",
                    "--disaggregation-mode",
                    "prefill",
                    "--kv-transfer-config",
                    "{\"kv_connector\":\"NixlConnector\",\"kv_role\":\"kv_producer\"}"
                  ],
                  "workingDir": "/workspace/examples/backends/vllm",
                  "env": [
                    {
                      "name": "HF_HOME",
                      "value": "/opt/models"
                    },
                    {
                      "name": "HF_TOKEN",
                      "value": "<your-hf-token>"
                    }
                  ],
                  "resources": {
                    "limits": {
                      "nvidia.com/gpu": "8"
                    },
                    "requests": {
                      "nvidia.com/gpu": "8"
                    }
                  },
                  "volumeMounts": [
                    {
                      "name": "model-cache",
                      "mountPath": "/opt/models"
                    }
                  ]
                }
              ],
              "volumes": [
                {
                  "name": "model-cache",
                  "persistentVolumeClaim": {
                    "claimName": "<pvc-claim-name>"
                  }
                }
              ]
            }
          }
        },
        {
          "name": "VllmDecodeWorker",
          "type": "decode",
          "replicas": 1,
          "sharedMemorySize": "80Gi",
          "podTemplate": {
            "spec": {
              "containers": [
                {
                  "name": "main",
                  "image": "nvcr.io/nvidia/ai-dynamo/vllm-runtime:1.6.2",
                  "command": [
                    "python3",
                    "-m",
                    "dynamo.vllm"
                  ],
                  "args": [
                    "--model",
                    "RedHatAI/Llama-3.3-70B-Instruct-FP8-dynamic",
                    "--served-model-name",
                    "RedHatAI/Llama-3.3-70B-Instruct-FP8-dynamic",
                    "--tensor-parallel-size",
                    "8",
                    "--data-parallel-size",
                    "1",
                    "--disable-log-requests",
                    "--gpu-memory-utilization",
                    "0.90",
                    "--no-enable-prefix-caching",
                    "--block-size",
                    "128",
                    "--disaggregation-mode",
                    "decode",
                    "--kv-transfer-config",
                    "{\"kv_connector\":\"NixlConnector\",\"kv_role\":\"kv_consumer\"}"
                  ],
                  "workingDir": "/workspace/examples/backends/vllm",
                  "env": [
                    {
                      "name": "HF_HOME",
                      "value": "/opt/models"
                    },
                    {
                      "name": "HF_TOKEN",
                      "value": "<your-hf-token>"
                    }
                  ],
                  "resources": {
                    "limits": {
                      "nvidia.com/gpu": "8"
                    },
                    "requests": {
                      "nvidia.com/gpu": "8"
                    }
                  },
                  "volumeMounts": [
                    {
                      "name": "model-cache",
                      "mountPath": "/opt/models"
                    }
                  ]
                }
              ],
              "volumes": [
                {
                  "name": "model-cache",
                  "persistentVolumeClaim": {
                    "claimName": "<pvc-claim-name>"
                  }
                }
              ]
            }
          }
        }
      ]
    }
  }
}'
```

</Tab>

<Tab title="CLI v2">

Follow the below steps. For more details, see [CLI reference](../../reference/cli/runai/runai_workload_submit.md):

1.  Save the following YAML file. Before submitting, update the following fields in the manifest:

    * `<pvc-claim-name>` - The claim name associated with the PVC created in [Step 3](disaggregated-dynamo.md#step-3-creating-a-pvc-data-source).
    * `<your-hf-token>` - Required only for gated Hugging Face models. Generate a token from your [Hugging Face account](https://huggingface.co/) and provide it to the workload as an environment variable.

    ```yaml
    apiVersion: nvidia.com/v1beta1
    kind: DynamoGraphDeployment
    metadata:
      name: llama3-70b-disagg-mn
    spec:
      backendFramework: vllm
      components:
      - name: Frontend
        type: frontend
        replicas: 1
        podTemplate:
          spec:
            containers:
            - name: main
              image: nvcr.io/nvidia/ai-dynamo/vllm-runtime:1.6.2
              workingDir: /workspace/examples/backends/vllm
              env:
              - name: HF_HOME
                value: /opt/models
              - name: HF_TOKEN
                value: <your-hf-token>
              volumeMounts:
              - name: model-cache
                mountPath: /opt/models
            volumes:
            - name: model-cache
              persistentVolumeClaim:
                claimName: <pvc-claim-name>
      - name: VllmPrefillWorker
        type: prefill
        replicas: 1
        sharedMemorySize: 80Gi
        podTemplate:
          spec:
            containers:
            - name: main
              image: nvcr.io/nvidia/ai-dynamo/vllm-runtime:1.6.2
              command:
              - python3
              - -m
              - dynamo.vllm
              args:
              - --model
              - RedHatAI/Llama-3.3-70B-Instruct-FP8-dynamic
              - --served-model-name
              - RedHatAI/Llama-3.3-70B-Instruct-FP8-dynamic
              - --tensor-parallel-size
              - '8'
              - --data-parallel-size
              - '1'
              - --disable-log-requests
              - --gpu-memory-utilization
              - '0.95'
              - --no-enable-prefix-caching
              - --block-size
              - '128'
              - --disaggregation-mode
              - prefill
              - --kv-transfer-config
              - '{"kv_connector":"NixlConnector","kv_role":"kv_producer"}'
              workingDir: /workspace/examples/backends/vllm
              env:
              - name: HF_HOME
                value: /opt/models
              - name: HF_TOKEN
                value: <your-hf-token>
              resources:
                limits:
                  nvidia.com/gpu: '8'
                requests:
                  nvidia.com/gpu: '8'
              volumeMounts:
              - name: model-cache
                mountPath: /opt/models
            volumes:
            - name: model-cache
              persistentVolumeClaim:
                claimName: <pvc-claim-name>
      - name: VllmDecodeWorker
        type: decode
        replicas: 1
        sharedMemorySize: 80Gi
        podTemplate:
          spec:
            containers:
            - name: main
              image: nvcr.io/nvidia/ai-dynamo/vllm-runtime:1.6.2
              command:
              - python3
              - -m
              - dynamo.vllm
              args:
              - --model
              - RedHatAI/Llama-3.3-70B-Instruct-FP8-dynamic
              - --served-model-name
              - RedHatAI/Llama-3.3-70B-Instruct-FP8-dynamic
              - --tensor-parallel-size
              - '8'
              - --data-parallel-size
              - '1'
              - --disable-log-requests
              - --gpu-memory-utilization
              - '0.90'
              - --no-enable-prefix-caching
              - --block-size
              - '128'
              - --disaggregation-mode
              - decode
              - --kv-transfer-config
              - '{"kv_connector":"NixlConnector","kv_role":"kv_consumer"}'
              workingDir: /workspace/examples/backends/vllm
              env:
              - name: HF_HOME
                value: /opt/models
              - name: HF_TOKEN
                value: <your-hf-token>
              resources:
                limits:
                  nvidia.com/gpu: '8'
                requests:
                  nvidia.com/gpu: '8'
              volumeMounts:
              - name: model-cache
                mountPath: /opt/models
            volumes:
            - name: model-cache
              persistentVolumeClaim:
                claimName: <pvc-claim-name>
    ```
2.  Run the following command. Make sure to update the below with the name of your project:

    ```bash
    runai workload submit \
      --file <name>.yaml \
      --project <project-name> \
      --mnnvl Required
    ```

</Tab>

</Tabs>

### Exposing the Frontend

Expose the frontend through the API or with `kubectl`. Both options work regardless of how you submitted the workload.

<Tabs>

<Tab title="API">

Update the workload with a networking configuration. NVIDIA Run:ai publishes the frontend Service through the route object you supply and, when you add authorization, restricts who can call it. This example uses a Kubernetes Ingress. For the other route types (Gateway API HTTPRoute and OpenShift Route) and the access levels (any signed-in user, listed users, or groups), refer to [Exposing a Workload Endpoint with Authorization](workload-endpoint-authorization.md).

1. Get the workload ID from the `metadata.id` field of the [Get Workloads](api:main-api:GET/api/v1/workloads) API response, or from the workload details in the UI.
2. Send an update request with the [Update workload spec](api:main-api:PUT/api/v2/workloads/{WorkloadV2Id}) API (`PUT /api/v2/workloads/<WORKLOAD-ID>`) and the access token from [Step 2](disaggregated-dynamo.md#step-2-creating-a-user-access-key). The request body must contain the same `manifest` that you submitted in [Step 4](disaggregated-dynamo.md#step-4-creating-the-workload), together with the following `metadata.configuration.networking` configuration. Update the following fields:
   * `<INGRESS-CLASS>` - The ingress controller class name configured in your cluster (for example, `haproxy`). Contact your administrator to obtain the correct value.
   * `<DEPLOYMENT-PREFIX>` - A unique prefix for the deployment endpoint (for example, `llama3-disagg`).
   * `<INFERENCE-DOMAIN>` - The suffix including the cluster [FQDN](../../installation-and-configuration/system-requirements/networking-setup.md#fqdn-and-dns). Combined with the prefix, this forms the full hostname for the workload endpoint (for example, `inference.mycorp.com` if your DNS wildcard covers `*.inference.mycorp.com`). You can retrieve the cluster domain via the [Get Clusters Minimal](api:main-api:GET/api/v1/clusters/minimal) API - use the `domain` field in the response.
   * `ref` - The frontend Service that Dynamo creates automatically for this workload (`llama3-70b-disagg-mn-frontend`), so NVIDIA Run:ai does not create a new one. Keep the value in the example.
   * `authorizationType` - The example uses `authenticatedUsers`, which allows any signed-in NVIDIA Run:ai user to call the endpoint. To restrict access to listed users or groups, refer to [Exposing a Workload Endpoint with Authorization](workload-endpoint-authorization.md).

```json
"metadata": {
  "configuration": {
    "networking": [{
      "services": [{
        "ref": { "name": "llama3-70b-disagg-mn-frontend", "port": 8000 },
        "authorization": { "authorizationType": "authenticatedUsers" }
      }],
      "externalAccess": {
        "ingress": {
          "apiVersion": "networking.k8s.io/v1",
          "kind": "Ingress",
          "metadata": { "name": "llama3-70b-disagg-mn-ingress" },
          "spec": {
            "ingressClassName": "<INGRESS-CLASS>",
            "rules": [{
              "host": "<DEPLOYMENT-PREFIX>.<INFERENCE-DOMAIN>",
              "http": {
                "paths": [{
                  "path": "/",
                  "pathType": "Prefix",
                  "backend": { "service": { "name": "llama3-70b-disagg-mn-frontend", "port": { "number": 8000 } } }
                }]
              }
            }]
          }
        }
      }
    }]
  }
}
```

</Tab>

<Tab title="kubectl">

To expose the frontend in Dynamo v1beta1, create a separate Ingress. Update the following fields:

* `<INGRESS-CLASS>` - The ingress controller class name configured in your cluster (for example, `haproxy`). Contact your administrator to obtain the correct value.
* `<DEPLOYMENT-PREFIX>` - A unique prefix for the deployment endpoint (for example, `llama3-disagg`).
* `<INFERENCE-DOMAIN>` - The suffix including the cluster [FQDN](../../installation-and-configuration/system-requirements/networking-setup.md#fqdn-and-dns). Combined with the prefix, this forms the full hostname for the workload endpoint (for example, `inference.mycorp.com` if your DNS wildcard covers `*.inference.mycorp.com`). You can retrieve the cluster domain via the [Get Clusters Minimal](api:main-api:GET/api/v1/clusters/minimal) API - use the `domain` field in the response.
* `<tls-secret-name>` - The name of a TLS Secret in the workload namespace that covers the endpoint hostname.

Save the following as `ingress.yaml`:

```yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: llama3-70b-disagg-mn
spec:
  ingressClassName: <INGRESS-CLASS>
  tls:
  - hosts:
    - <DEPLOYMENT-PREFIX>.<INFERENCE-DOMAIN>
    secretName: <tls-secret-name>
  rules:
  - host: <DEPLOYMENT-PREFIX>.<INFERENCE-DOMAIN>
    http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            name: llama3-70b-disagg-mn-frontend
            port:
              number: 8000
```

Apply it in the workload namespace. The TLS Secret must exist in that namespace, and the hostname must resolve to the Ingress controller:

```bash
kubectl apply --namespace <project-namespace> -f ingress.yaml
```

</Tab>

</Tabs>

## Step 5: Verifying the Workload Status

After submitting the workload, wait for it to reach the Running status in the [Workloads](../../workloads-in-nvidia-run-ai/workloads.md) table. A workload becomes Ready to accept inference requests only after all its pods have fully initialized, including model loading.

Large models may require several minutes to load their weights, especially when the model is stored on a PVC. During this time, the workload may remain in **Initializing** even though pods are already running.

To monitor progress, select the workload and click the SHOW DETAILS button at the upper-right side of the action bar. The details pane appears, presenting the Logs tab to track model-download and model-loading progress. Select the relevant pod from the dropdown and review the pod logs.

Once the workload reaches **Running** and shows an available **Connection**, you can proceed to access the inference endpoint.

## Step 6: Accessing the Inference Workload

You can programmatically consume an inference workload via API by making direct calls to the serving endpoint, typically from other workloads or external integrations. Once an inference workload is deployed, the serving endpoint URL appears in the **Connections** column of the [Workloads](../../workloads-in-nvidia-run-ai/workloads.md) table. To retrieve the service endpoint programmatically, use the [Get Workloads](api:main-api:GET/api/v1/workloads) API. The endpoint URL will be available in the response body under `endpoints`.

<Note>

**Note**

For clusters below version 2.25, the endpoint URL will be available in the response body under `urls`.

</Note>

```bash
#replace <serving-endpoint-url> and <model-name> (e.g. "meta-llama/Llama-3.1-8B-Instruct")
curl <serving-endpoint-url>/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "<model-name>",
    "messages": [{
      "role": "user",
      "content": "Tell me about NVIDIA Dynamo"
    }]
  }'
```

<Note>

**Note**

The inference serving endpoint is not protected when you expose the frontend with `kubectl`, because the separate Ingress bypasses authorization. To restrict access to authenticated users, listed users, or groups, expose the frontend through the API with an `authorization` object, as described in [Exposing the Frontend](disaggregated-dynamo.md#exposing-the-frontend). For more details, refer to [Exposing a Workload Endpoint with Authorization](workload-endpoint-authorization.md).

</Note>
