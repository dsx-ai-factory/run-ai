# Clusters

This guide explains the procedure to view and manage Clusters.

The Cluster table provides a quick and easy way to see the status of your cluster.

## Clusters Table

The Clusters table can be found under **Resources** in the NVIDIA Run:ai platform.

The clusters table provides a list of the clusters added to NVIDIA Run:ai platform, along with their status.

<figure><img src="../../assets/clusters-new.png" alt=""/><figcaption></figcaption></figure>

The clusters table consists of the following columns:

| Column                        | Description                                                                                                                                                                                                                                                                                                                 |
| ----------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Cluster                       | The name of the cluster                                                                                                                                                                                                                                                                                                     |
| Kubernetes distribution       | The flavor of Kubernetes distribution                                                                                                                                                                                                                                                                                       |
| Kubernetes version            | The version of Kubernetes installed                                                                                                                                                                                                                                                                                         |
| Status                        | The status of the cluster. For more information see the [table below](clusters.md#cluster-status). Hover over the information icon for a short description and links to troubleshooting                                                                                                                                     |
| Last connected                | <p>Indicates the most recent time the cluster successfully connected to the control plane.</p><ul><li>If the cluster is currently connected, the value is displayed as Now.</li><li>If the cluster is disconnected or has experienced issues, the exact timestamp of the last successful connection is displayed.</li></ul> |
| Network topologies            | The network topologies associated with the cluster                                                                                                                                                                                                                                                                          |
| Creation time                 | The timestamp when the cluster was created                                                                                                                                                                                                                                                                                  |
| URL                           | The URL that was given to the cluster                                                                                                                                                                                                                                                                                       |
| NVIDIA Run:ai cluster version | The NVIDIA Run:ai version installed on the cluster                                                                                                                                                                                                                                                                          |
| NVIDIA Run:ai cluster UUID    | The unique ID of the cluster                                                                                                                                                                                                                                                                                                |

### Cluster Status

| Status                | Description                                                                                                                                                                                          |
| --------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Waiting to connect    | The cluster has never been connected.                                                                                                                                                                |
| Disconnected          | There is no communication from the cluster to the Control plane. This may be due to a network issue. [See troubleshooting scenarios.](clusters.md#troubleshooting-scenarios)                         |
| Missing prerequisites | Some prerequisites are missing from the cluster. As a result, some features may be impacted. If the cluster's NVIDIA GPU Operator version does not meet the minimum required for GPU fractions, this is shown as a separate reason stating that GPU fractions are not supported. See [Prerequisites and Features](../installation/guided-installation/prerequisites-and-features.md) for the required versions, and [troubleshooting scenarios](clusters.md#troubleshooting-scenarios) below. |
| Service issues        | At least one of the services is not working properly. You can view the list of nonfunctioning services for more information. [See troubleshooting scenarios.](clusters.md#troubleshooting-scenarios) |
| Connected             | The NVIDIA Run:ai cluster is connected, and all NVIDIA Run:ai services are running.                                                                                                                  |

### Network Topologies Associated with the Cluster

Click one of the values in the Network topologies column to view the list of network topologies and their parameters.

| Column        | Description                                                           |
| ------------- | --------------------------------------------------------------------- |
| Topology      | The name of the topology                                              |
| Labels        | The ordered set of node label keys that define the topology hierarchy |
| Node pools    | The node pool(s) the network topology is associated with              |
| Created by    | The user who created the network topology                             |
| Creation time | The timestamp of when the network topology was created                |

### Customizing the Table View

* Filter - Click ADD FILTER, select the column to filter by, and enter the filter values
* Search - Click SEARCH and type the value to search by
* Sort - Click each column header to sort by
* Column selection - Click COLUMNS and select the columns to display in the table
* Download table - Click MORE and then Click Download as CSV. Export to CSV is limited to 20,000 rows.

## Adding a New Cluster

Use the cluster wizard to register a new NVIDIA Run:ai cluster and get the commands to install it.

### **Setup**

1. In the NVIDIA Run:ai UI, go to **Resources -> Clusters** and click **NEW CLUSTER**.
2. Enter a unique **name** for your cluster.
3. Optional: Choose the NVIDIA Run:ai cluster version (latest, by default).
4. For self-hosted deployments with cluster version 3.0 and above, select the **Installation type**:
   * **[Guided (recommended)](../installation/guided-installation/README.md)** - Use the `runai-installer` CLI. The installer reads a single configuration YAML file, validates it against your Kubernetes cluster, and installs every required component. This option is selected by default.
   * **[Manual Helm](../installation/install-using-helm/preparations.md)** - Install the cluster yourself by running the Helm charts.
5. Manual Helm only (the only option for versions earlier than 3.0): Set the cluster location:
   * **Same as control plane** - Install the NVIDIA Run:ai cluster on the same Kubernetes cluster as the NVIDIA Run:ai control plane.
   * **Remote control plane** - Install the NVIDIA Run:ai cluster on a different Kubernetes cluster than the NVIDIA Run:ai control plane. Enter the Cluster URL. For more information, see [Fully Qualified Domain Name](../system-requirements/networking-setup.md#fqdn-and-dns) requirement.
6. Click **CONTINUE**

<Note>

**Note**

* The wizard's **Guided** option supports only installing the cluster on the same Kubernetes cluster as the control plane. To install the cluster on a different Kubernetes cluster, select **Manual Helm**, or follow the [Guided Installation](../installation/guided-installation/README.md) guide to write the installer configuration yourself.
* After you click **CONTINUE**, the cluster is created and you can no longer go back to the setup step.

</Note>

### Installation Instructions

<Note>

**Note**

The bootstrap token in the installation instructions expires 2 hours after the wizard generates it. If it expires, go to the Clusters table, select the cluster, and click **Get installation instructions** to get a new one. The new instructions use the installation type you selected when you created the cluster. For a non-interactive installation, see [Long-Lived Installation Credentials](#long-lived-installation-credentials).

</Note>

The instructions depend on the installation type you selected.

<Tabs>

<Tab title="Guided">

1. Download the installer by running the command shown in the wizard. The wizard detects the operating system and CPU architecture of your browser and shows the matching command. If you run the installer on a different machine, replace the file name at the end of the URL with the one for that machine: `runai-installer-linux-amd64`, `runai-installer-linux-arm64`, `runai-installer-darwin-amd64` (macOS, Intel) or `runai-installer-darwin-arm64` (macOS, Apple Silicon). For example, on Linux with an x86-64 (Intel or AMD) CPU:

   ```sh
   # Linux, x86-64 (Intel or AMD)
   curl -fLo runai-installer \
     https://github.com/dsx-ai-factory/run-ai/releases/download/<VERSION>/runai-installer-linux-amd64 \
     && chmod +x runai-installer
   ```

   For more information, see the [Preparations](../installation/guided-installation/connected/preparations.md) guide.
2. Install the cluster by running the command shown in the wizard. The command creates a `cluster.yaml` file with the cluster details and then runs the installer with that file. For example:

   ```sh
   cat > cluster.yaml <<'EOF'
   install:
     mode: runai_cluster_only
     connectivity: connected

   externalConnection:
     type: ingress
     ingress:
       className: <INGRESS_CLASS>

   cluster:
     enabled: true
     name: <CLUSTER_NAME>
     version: <VERSION>
     domain: <DOMAIN>
     controlPlaneUrl: <CONTROL_PLANE_URL>
     uid: <CLUSTER_UID>
     bootstrapToken: <BOOTSTRAP_TOKEN>

   prerequisites:
     gpuOperator:
       mode: install
   EOF
   ./runai-installer install --config cluster.yaml --yes
   ```

   For more information, see the [Guided Installation](../installation/guided-installation/README.md) guide.

   <Note>

   **Note**

   * The ingress class in the command is the ingress class used by the control plane.
   * When FIPS mode is enabled, the command also includes a `customHelmValues` section under `cluster`, with `global.fipsMode` set to the FIPS mode.
   * If the control plane uses a certificate signed by a local certificate authority, add the CA certificate chain under `cluster` in the command's YAML before you run the command. The installer creates the CA secret and enables the custom CA. For more information, see the [Guided Installation configuration reference](../installation/guided-installation/configuration-reference.md).

     ```yaml
     cluster:
       tls:
         caChainPath: /path/to/ca-chain.pem
     ```

   </Note>
3. Click **DONE**.

</Tab>

<Tab title="Manual Helm">

1. Complete the installation requirements. For more information, see the [Preparations](../installation/install-using-helm/preparations.md) guide.
2. Install the cluster by running the commands shown in the wizard on your Kubernetes cluster. For example:

   ```sh
   helm repo add runai https://helm.ngc.nvidia.com/nvidia/runai-oss --force-update
   helm repo update
   helm upgrade -i runai-cluster runai/runai-cluster -n runai \
     --set controlPlane.url=<CONTROL_PLANE_URL> \
     --set controlPlane.bootstrapToken=<BOOTSTRAP_TOKEN> \
     --set cluster.uid=<CLUSTER_UID> \
     --set cluster.url=<CLUSTER_URL> \
     --version="<VERSION>" \
     --create-namespace \
     --set clusterConfig.global.ingress.ingressClass=<INGRESS_CLASS> \
     --set global.fipsMode=<FIPS_MODE>
   ```

   For more information, see the [Manual Helm](../installation/install-using-helm/helm-install.md) guide.

   <Note>

   **Note**

   * The recommended ingress controller is HAProxy. If you are using a different ingress controller, update the ingress class to match the ingress controller configured during the [control plane installation](../installation/install-using-helm/install-control-plane.md).
   * If the control plane uses a custom certificate authority, the command also includes `--set global.customCA.enabled=true`.
   * Keep the remaining `--set` values exactly as generated by the UI.

   </Note>

3. Click **DONE**.

</Tab>

</Tabs>

The cluster is displayed in the table with the status **Waiting to connect**. Once installation is complete, the cluster status changes to **Connected**.

## Long-Lived Installation Credentials

By default, the installation command generated for a cluster contains a bootstrap token that expires 2 hours after it is generated. When the installation runs without a person in the loop, for example from an automation pipeline, use a long-lived credential instead: a dedicated service account with the predefined **Cluster installer** role.

The **Cluster installer** role is a system role that you assign at cluster scope. It grants one permission, **Cluster configuration (read)**, and does not grant any permissions inside the Kubernetes cluster. The user or pipeline that runs the Helm command still needs the `cluster-admin` role, as described in [Install the Cluster](../installation/install-using-helm/helm-install.md). A service account with this role can read the control plane configuration of the cluster it is assigned to. It cannot read any other cluster, and it cannot list clusters, users, projects, or any other entity.

### Prerequisites

* The control plane URL, and a user that can create service accounts and access rules, such as a System administrator
* An existing cluster in the control plane. Copy the cluster UUID from **Resources** -> **Clusters**, or from the response of `GET /api/v1/clusters`

### Create the Service Account

<Tabs>

<Tab title="UI">

1. Go to **Access** -> **Service accounts** and click **+NEW SERVICE ACCOUNT**
2. Enter a name, for example `cluster-installer`, and click **CREATE**
3. In the review step, copy the **Client ID** and the **Client secret**. Use the eye icon to reveal the secret
4. Click **ADD ACCESS RULES**
5. In the **Role** list, select **Cluster installer**
6. Click the scope picker, select the cluster (not the tenant), click **APPLY**, and then click **SAVE RULE**
7. Click **CLOSE**

Under **Access** -> **Access rules**, the new rule shows the service account, the role **Cluster installer**, and the cluster scope.

</Tab>

<Tab title="API">

Set the variables once:

```bash
CP_URL=<CONTROL_PLANE_URL>
CLUSTER_UUID=<CLUSTER_UUID>
SA_NAME=<SERVICE_ACCOUNT_NAME>
```

1. Get an access token for a user with permission to create service accounts and access rules. See the [Tokens](api:main-api:POST/api/v2/token) API reference for more details:

   ```bash
   ADMIN_TOKEN=$(curl -s -X POST $CP_URL/api/v2/token \
     -H 'Content-Type: application/x-www-form-urlencoded' \
     --data-urlencode 'grant_type=password' \
     --data-urlencode 'username=<ADMIN_USERNAME>' \
     --data-urlencode 'password=<ADMIN_PASSWORD>' \
     | jq -r .access_token)
   ```

2. Create the service account:

   ```bash
   curl -s -X POST $CP_URL/api/v1/service-accounts \
     -H "Authorization: Bearer $ADMIN_TOKEN" -H 'Content-Type: application/json' \
     -d "{\"name\":\"$SA_NAME\"}"
   ```

   The response (201) includes the `clientId` and the `clientSecret`. The client secret is returned only once, so store it securely:

   ```json
   {"id":"<SERVICE_ACCOUNT_ID>","name":"<SERVICE_ACCOUNT_NAME>","clientId":"<CLIENT_ID>","clientSecret":"<CLIENT_SECRET>"}
   ```

3. Find the ID of the predefined **Cluster installer** role:

   ```bash
   ROLE_ID=$(curl -s "$CP_URL/api/v2/authorization/roles?filterBy=name==Cluster%20installer" \
     -H "Authorization: Bearer $ADMIN_TOKEN" | jq -r '.roles[0].id')
   ```

4. Assign the role to the service account, scoped to the cluster:

   ```bash
   curl -s -X POST $CP_URL/api/v1/authorization/access-rules \
     -H "Authorization: Bearer $ADMIN_TOKEN" -H 'Content-Type: application/json' \
     -d "{\"subjectId\":\"$SA_NAME\",\"subjectType\":\"service-account\",\"roleId\":$ROLE_ID,\"scopeType\":\"cluster\",\"scopeId\":\"$CLUSTER_UUID\"}"
   ```

For the full set of actions, see the [Service accounts](api:main-api:GET/api/v1/service-accounts) and [Access rules](api:main-api:GET/api/v1/authorization/access-rules) API references.

</Tab>

</Tabs>

### Use the Credentials to Install the Cluster

Both flows produce a client ID and a client secret. Store the client secret in a Kubernetes Secret in the `runai` namespace, and reference it from the cluster Helm chart:

1. Create the Secret:

   ```bash
   kubectl create namespace runai --dry-run=client -o yaml | kubectl apply -f -
   kubectl create secret generic runai-cluster-installer -n runai \
     --from-literal=client-secret=<CLIENT_SECRET>
   ```

2. Install the cluster chart. Use the same command as in [Install the Cluster](../installation/install-using-helm/helm-install.md), and replace the `controlPlane.bootstrapToken` flag with the following flags:

   ```bash
   helm upgrade -i runai-cluster runai/runai-cluster -n runai \
     --set cluster.uid=<CLUSTER_UUID> \
     --set controlPlane.url=<CONTROL_PLANE_URL> \
     --set controlPlane.clientID=<CLIENT_ID> \
     --set controlPlane.existingSecret=runai-cluster-installer \
     --set controlPlane.secretKeys.clientSecret=client-secret
   ```

   * `controlPlane.clientID` - The client ID of the service account. Always set it. The chart default is the internal installer client
   * `controlPlane.existingSecret` - The name of the Secret that holds the client secret. When set, `controlPlane.clientSecret` is ignored.
   * `controlPlane.secretKeys.clientSecret` - The key inside that Secret. The default is `client-secret`

<Note>

**Note**

The client secret cannot be displayed again. If it is lost, regenerate it as described in [Regenerating a Client Secret](../../platform-management/authentication/service-accounts.md#regenerating-a-client-secret). Regenerating a secret revokes the previous one.

</Note>

## Managing Network Topologies

Network topologies optimize placement and accelerate distributed workloads by keeping pods on nodes that are as close to each other as possible in the network. For more details, see [Accelerating workloads with network topology-aware scheduling](../../platform-management/aiinitiatives/resources/topology-aware-scheduling/README.md).

To add topologies that represent the cluster's network:

1. Select the cluster you want to add a network topology for
2. In the top action bar, click **NETWORK TOPOLOGIES**
3. In the **Network Topologies Associated with \<Cluster Name>** modal, click **+ NETWORK TOPOLOGY**
4. Enter a unique **name** for the topology. If the name already exists, you will be requested to enter a different name.
5. Click **+ LABEL** to add the node label keys that represent the network hierarchy
   * Order labels from farthest (first) to closest (last)
   * Ensure the labels match the corresponding keys on the nodes. For example: `cloud.provider.com/topology-block`, `cloud.provider.com/topology-rack`, `kubernetes.io/hostname`
   * Drag labels to adjust their order if needed
6. Click **SAVE NETWORK TOPOLOGY**

After creating the network topology, the administrator must associate it with the relevant node pool(s). See [Node pools](../../platform-management/aiinitiatives/resources/node-pools.md) for more details:

* If you are using the default node pool (that is, no additional node pools are defined), attach the topology to the default node pool.
* If different node pools have different topologies, each node pool must be linked to its corresponding topology.
* If the entire cluster shares the same topology, link the same topology to all node pools.

## Removing a Cluster

1. Select the cluster you want to remove
2. Click **REMOVE**
3. A dialog appears: Make sure to carefully read the message before removing
4. Click **REMOVE** to confirm the removal.

## Using the API

Go to the [Clusters](api:main-api:GET/api/v1/clusters) API reference to view the available actions

## Using MCP

The NVIDIA Run:ai MCP server exposes [Cluster and Infrastructure](../../agents/tools-reference.md#cluster-and-infrastructure) tools to inspect clusters via natural language:

* `get_cluster_physical_inventory` - see a cluster's GPU nodes, GPU models, and total, allocatable, allocated, and free GPUs, CPU cores, and memory
* `get_cluster_infrastructure_health` - see nodes that are NotReady or Unknown, with their conditions, taints, and GPU counts
* `get_cluster_metrics` - track a cluster's GPU and CPU capacity and utilization over time

See [AI Agents](../../agents/overview.md) for setup.

## Troubleshooting

Before starting, make sure you have access to the Kubernetes cluster where NVIDIA Run:ai is deployed with the necessary permissions

### Troubleshooting Scenarios

<Accordion title="Cluster disconnected">

**Cluster disconnected**

**Description:** When the cluster's status is ‘disconnected’, there is no communication from the cluster services reaching the NVIDIA Run:ai Platform. This may be due to networking issues or issues with NVIDIA Run:ai services.

**Mitigation:**

1. Check NVIDIA Run:ai’s services status:
   1. Open your terminal
   2. Make sure you have access to the Kubernetes cluster with permissions to view pods
   3.  Copy and paste the following command to verify that NVIDIA Run:ai’s services are running:

       ```bash
       kubectl get pods -n runai | grep -E 'runai-agent|cluster-sync|assets-sync'
       ```
   4. If any of the services are not running, see the ‘cluster has service issues’ scenario.
2. **Check the network connection**
   1. Open your terminal
   2. Make sure you have access to the Kubernetes cluster with permissions to create pods
   3.  Copy and paste the following command to create a connectivity check pod:

       ```bash
       kubectl run control-plane-connectivity-check -n runai --image=wbitt/network-multitool --command -- /bin/sh -c 'curl -sSf <control-plane-endpoint> > /dev/null && echo "Connection Successful" || echo "Failed connecting to the Control Plane"'
       ```
   4. Replace `<control-plane-endpoint>` with the URL of the Control Plane in your environment. If the pod fails to connect to the Control Plane, check for potential network policies
3. **Check and modify the network policies**
   1. Open your terminal
   2.  Copy and paste the following command to check the existence of network policies:

       ```bash
       kubectl get networkpolicies -n runai
       ```
   3.  Review the policies to ensure that they allow traffic from the NVIDIA Run:ai namespace to the Control Plane. If necessary, update the policies to allow the required traffic

       Example of allowing traffic:

       ```yaml
       apiVersion: networking.k8s.io/v1
       kind: NetworkPolicy
       metadata:
         name: allow-control-plane-traffic
         namespace: runai
       spec:
         podSelector:
           matchLabels:
             app: runai
         policyTypes:
           - Ingress
           - Egress
         egress:
           - to:
               - ipBlock:
                   cidr: <control-plane-ip-range>
             ports:
               - protocol: TCP
                 port: <control-plane-port>
         ingress:
           - from:
               - ipBlock:
                   cidr: <control-plane-ip-range>
             ports:
               - protocol: TCP
                 port: <control-plane-port>
       ```
   4. Check infrastructure-level configurations:
      * Ensure that firewall rules and security groups allow traffic between your Kubernetes cluster and the Control Plane
      * Verify required ports and protocols:
        * Ensure that the necessary ports and protocols for NVIDIA Run:ai’s services are not blocked by any firewalls or security groups
4. **Check NVIDIA Run:ai services logs**
   1. Open your terminal
   2. Make sure you have access to the Kubernetes cluster with permissions to view logs
   3.  Copy and paste the following commands to view the logs of the NVIDIA Run:ai services:

       ```bash
       kubectl logs deployment/runai-agent -n runai
       kubectl logs deployment/cluster-sync -n runai
       kubectl logs deployment/assets-sync -n runai
       ```
   4. Try to identify the problem from the logs. If you cannot resolve the issue, continue to the next step.
5.  **Diagnosing internal network issues:**\
    NVIDIA Run:ai operates on Kubernetes, which uses its internal subnet and DNS services for communication between pods and services. If you find connectivity issues in the logs, the problem might be related to Kubernetes' internal networking.

    To diagnose DNS or connectivity issues, you can start a debugging Pod with networking utilities:

    1.  Copy the following command to your terminal, to start a pod with networking tools:

        ```bash
        kubectl run -i --tty netutils --image=dersimn/netutils -- bash
        ```

        This command creates an interactive pod (`netutils`) where you can use networking commands like `ping`, `curl`, `nslookup`, etc., to troubleshoot network issues.
    2. Use this pod to perform network resolution tests and other diagnostics to identify any DNS or connectivity problems within your Kubernetes Cluster.

</Accordion>

<Accordion title="Cluster disconnected due to a faulty GPU node">

**Cluster disconnected due to a faulty GPU node**

**Description:** A single faulty GPU node can cause the entire cluster to show a **Disconnected** status in the NVIDIA Run:ai platform, even when all other nodes are healthy. This typically occurs when the node is stuck in GPU validation and the NVIDIA Run:ai system DaemonSets cannot complete initialization on it. This happens because the NVIDIA Run:ai platform evaluates cluster health based on all system DaemonSet pods being available. A single stuck pod causes the DaemonSet to report as unavailable, which cascades to the cluster-level health status.

Cordoning the node is not sufficient. A common first response is to cordon the faulty node using `kubectl cordon`. However, cordoning only prevents new pods from being scheduled on the node. It does not evict pods that already tolerate the `node.kubernetes.io/unschedulable` taint. The NVIDIA Run:ai system DaemonSets tolerate this taint by default. As a result, their pods remain running (or stuck) on the cordoned node, and the cluster continues to report as Disconnected.

**Mitigation:** These steps require `cluster-admin` permissions to taint nodes. To isolate the faulty node and allow the cluster to recover:

1. Add a custom taint to the faulty node to prevent new DaemonSet pods from being scheduled on it:

    ```bash
    kubectl taint node <node-name> runai/gpu-fault=true:NoSchedule
    ```
2. Identify the stuck DaemonSet pod on the faulty node:

    ```bash
    kubectl -n runai get pods --field-selector spec.nodeName=<node-name>
    ```
3. Delete the stuck pod. The taint from step 1 prevents the DaemonSet controller from recreating it, which reduces the expected pod count and allows the DaemonSet to report as fully available:

    ```bash
    kubectl -n runai delete pod <pod-name>
    ```
4. Verify the cluster status returns to **Connected** in the NVIDIA Run:ai platform UI.
5. After the hardware issue on the node is resolved, remove the taint:

    ```bash
    kubectl taint node <node-name> runai/gpu-fault=true:NoSchedule-
    ```

<Note>

**Note**

If the node has no workloads worth preserving on its remaining healthy GPUs, a full drain and reboot (`kubectl drain <node-name> --ignore-daemonsets --delete-emptydir-data`) is an alternative approach. This resolves the underlying hardware fault directly and the taint workaround is not needed.

</Note>

</Accordion>

<Accordion title="Cluster has service issues">

**Cluster has service issues**

**Description:** When a cluster's status is ‘Has service issues\`, it means that one or more NVIDIA Run:ai services running in the cluster are not available.

**Mitigation:**

1. **Verify non-functioning services**
   1. Open your terminal
   2. Make sure you have access to the Kubernetes cluster with permissions to view the `runaiconfig` resource
   3.  Copy and paste the following command to determine which services are not functioning:

       ```bash
       kubectl get runaiconfig -n runai runai -ojson | jq -r '.status.conditions | map(select(.type == "Available"))'
       ```
2. **Check for Kubernetes events**
   1. Open your terminal
   2. Make sure you have access to the Kubernetes cluster with permissions to view events
   3.  Copy and paste the following command to get all [Kubernetes events](https://kubernetes.io/docs/reference/kubernetes-api/cluster-resources/event-v1/):

       ```bash
       kubectl get events -A
       ```
3. **Inspect resource details**
   1. Open your terminal
   2. Make sure you have access to the Kubernetes cluster with permissions to describe resources
   3.  Copy and paste the following command to check the details of the required resource:

       ```bash
       kubectl describe <resource_type> <name>
       ```

</Accordion>

<Accordion title="Cluster is waiting to connect">

**Cluster is waiting to connect**

**Description:** When the cluster's status is ‘waiting to connect’, it means that no communication from the cluster services reaches the NVIDIA Run:ai Platform. This may be due to networking issues or issues with NVIDIA Run:ai services.

**Mitigation:**

1. **Check NVIDIA Run:ai’s services status**
   1. Open your terminal
   2. Make sure you have access to the Kubernetes cluster with permissions to view pods
   3.  Copy and paste the following command to verify that NVIDIA Run:ai’s services are running:

       ```bash
       kubectl get pods -n runai | grep -E 'runai-agent|cluster-sync|assets-sync'
       ```
   4. If any of the services are not running, see the ‘cluster has service issues’ scenario.
2. **Check the network connection**
   1. Open your terminal
   2. Make sure you have access to the Kubernetes cluster with permissions to create pods
   3.  Copy and paste the following command to create a connectivity check pod:

       ```bash
       kubectl run control-plane-connectivity-check -n runai --image=wbitt/network-multitool --command -- /bin/sh -c 'curl -sSf <control-plane-endpoint> > /dev/null && echo "Connection Successful" || echo "Failed connecting to the Control Plane"'
       ```
   4. Replace `<control-plane-endpoint>` with the URL of the Control Plane in your environment. If the pod fails to connect to the Control Plane, check for potential network policies:
3. **Check and modify the network policies**
   1. Open your terminal
   2.  Copy and paste the following command to check the existence of network policies:

       ```bash
       kubectl get networkpolicies -n runai
       ```
   3. Review the policies to ensure that they allow traffic from the NVIDIA Run:ai namespace to the Control Plane. If necessary, update the policies to allow the required traffic
   4.  Example of allowing traffic:

       ```yaml
       apiVersion: networking.k8s.io/v1
       kind: NetworkPolicy
       metadata:
         name: allow-control-plane-traffic
         namespace: runai
       spec:
         podSelector:
           matchLabels:
             app: runai
         policyTypes:
           - Ingress
           - Egress
         egress:
           - to:
               - ipBlock:
                   cidr: <control-plane-ip-range>
             ports:
               - protocol: TCP
                 port: <control-plane-port>
         ingress:
           - from:
               - ipBlock:
                   cidr: <control-plane-ip-range>
             ports:
               - protocol: TCP
                 port: <control-plane-port>
       ```
   5. Check infrastructure-level configurations:
   6. Ensure that firewall rules and security groups allow traffic between your Kubernetes cluster and the Control Plane
   7. Verify required ports and protocols:
      * Ensure that the necessary ports and protocols for NVIDIA Run:ai’s services are not blocked by any firewalls or security groups
4. **Check NVIDIA Run:ai services logs**
   1. Open your terminal
   2. Make sure you have access to the Kubernetes cluster with permissions to view logs
   3.  Copy and paste the following commands to view the logs of the NVIDIA Run:ai services:

       ```bash
       kubectl logs deployment/runai-agent -n runai
       kubectl logs deployment/cluster-sync -n runai
       kubectl logs deployment/assets-sync -n runai
       ```
   4. Try to identify the problem from the logs. If you cannot resolve the issue, continue to the next step

</Accordion>

<Accordion title="Cluster is missing prerequisites">

**Cluster is missing prerequisites**

**Description:** When a cluster's status displays Missing prerequisites, it indicates that at least one of the Mandatory Prerequisites has not been fulfilled. In such cases, NVIDIA Run:ai services may not function properly.

One specific case is GPU fractions readiness: if the cluster's NVIDIA GPU Operator version does not meet the minimum required version, or the cluster otherwise does not meet the prerequisites for GPU fractions, the status message names the reason and states that GPU fractions are not supported. This does not block the rest of the cluster from functioning; only GPU fractions are affected. To resolve this, update the installation to meet the GPU fractions prerequisites, for example by upgrading the NVIDIA GPU Operator to the required version. See [Prerequisites and Features](../installation/guided-installation/prerequisites-and-features.md#nvidia-gpu-operator) for the required versions.

**Mitigation:**

If you have ensured that all prerequisites are installed and the status still shows _missing prerequisites_, follow these steps:

1. Check the message in the NVIDIA Run:ai platform for further details regarding the missing prerequisites.
2. **Inspect the** `runai-public` ConfigMap:
   1.  Open your terminal. In the terminal, type the following command to list all ConfigMaps in the `runai` namespace:

       ```bash
       kubectl get configmap runai-public -n runai
       ```
3. **Describe the ConfigMap**
   1. Locate the ConfigMap named `runai-public` from the list
   2.  To view the detailed contents of this ConfigMap, type the following command:

       ```bash
       kubectl describe configmap runai-public -n runai
       ```
4. **Find Missing Prerequisites**
   1. In the output displayed, look for a section labeled `dependencies.required`
   2. This section provides detailed information about any missing resources or prerequisites. Review this information to identify what is needed

</Accordion>

<Accordion title="GPU fractions are not ready because the MPS daemon runs out of memory">

**GPU fractions are not ready because the MPS daemon runs out of memory**

**Description:** On each GPU node, the `gpu-fractioning-mpsd` DaemonSet runs the NVIDIA Multi-Process Service (MPS) control daemon that GPU fractions rely on. The memory of this daemon grows with the number of GPUs on the node. When it reaches the container memory limit, Kubernetes stops the container with `OOMKilled`. The `GpuFractioningConfig` named `default` then reports `Ready=False`, and the cluster shows Missing prerequisites with a `gpu-fractioning` reason that starts with `not ready: MpsdReady`.

The gpu-fractioning operator restores the DaemonSet spec that it manages, so editing the DaemonSet does not change the limit. From gpu-fractioning v0.1.9, the default memory limit of the `mpsd` container is `1Gi` instead of `256Mi`, and you can override its requests and limits through the cluster Helm values.

**Mitigation:**

1. List the MPS daemon pods and look for pods that keep restarting or are in `CrashLoopBackOff`:

    ```bash
    kubectl get pods -n runai -l app.kubernetes.io/managed-by=gpu-fractioning,app.kubernetes.io/component=mpsd
    ```
2. Describe one of these pods and confirm that the last state of the `mpsd` container is `Terminated` with reason `OOMKilled`:

    ```bash
    kubectl describe pod <pod-name> -n runai
    ```
3. Check the gpu-fractioning chart version that the cluster runs. If it is earlier than v0.1.9, first upgrade NVIDIA Run:ai to version 3.0.24 or later, whose cluster chart bundles gpu-fractioning v0.1.9. Upgrade the control plane first and then the cluster, to the same version, as described in [Upgrade NVIDIA Run:ai](../upgrade/upgrade.md):

    ```bash
    kubectl get gpufractioningconfig default -o jsonpath='{.metadata.labels.helm\.sh/chart}'
    ```
4. Create a `values.yaml` file that sets a higher memory limit for the `mpsd` container. Refer to [Helm Chart Values](../configuration/cluster-config.md#helm-chart-values) for details. For example:

    ```yaml
    # values.yaml
    kai-resource-management:
      kai-scheduler:
        gpu-fractioning:
          mpsd:
            resources:
              limits:
                memory: 2Gi
    ```
5. Apply the file to the `runai-cluster` release with Helm. This also applies to a cluster installed with [Guided Installation](../installation/guided-installation/README.md): the installer skips a cluster release that already exists, so changing `cluster.customHelmValues` in `config.yaml` does not update it. Set `<VERSION>` to the chart version that the cluster runs now, shown as `runai-cluster-<VERSION>` in the `CHART` column of `helm list`. `--reuse-values` keeps the values of the current release and adds the ones in `values.yaml`:

    ```bash
    helm list -n runai --filter runai-cluster
    helm repo add runai https://helm.ngc.nvidia.com/nvidia/runai-oss --force-update
    helm repo update
    helm upgrade runai-cluster runai/runai-cluster -n runai \
      --version "<VERSION>" \
      --reuse-values \
      -f values.yaml
    ```

    In air-gapped environments, skip `helm repo add` and `helm repo update`, replace `runai/runai-cluster` with `<WORKING_DIR>/bundle/charts/runai-cluster-<VERSION>.tgz`, where `<WORKING_DIR>` is the `workingDir` you passed to `airgap load`, and remove `--version`. If the release was installed with Helm 4, append `--server-side=false`, as described in [Helm](../upgrade/upgrade.md#helm). Releases installed with Helm 3.x do not need it. The chart writes the value to `spec.mpsDaemon.resources` of `GpuFractioningConfig/default`, and the operator applies it to the `gpu-fractioning-mpsd` DaemonSet. The upgrade restarts the MPS daemon pods on every GPU node, so plan it for a maintenance window.
6. Verify that the value reached the `GpuFractioningConfig` and that the MPS daemon pods are running:

    ```bash
    kubectl get gpufractioningconfig default -o jsonpath='{.spec.mpsDaemon.resources}'
    kubectl get pods -n runai -l app.kubernetes.io/managed-by=gpu-fractioning,app.kubernetes.io/component=mpsd
    ```
7. Keep `values.yaml` for later upgrades. The command in [Upgrade the Cluster](../upgrade/upgrade.md#upgrade-the-cluster) passes values with `--set` and without `--reuse-values`, so Helm replaces the values of the current release, and the memory limit returns to the chart default. Add `-f values.yaml` to that command to keep the limit.

</Accordion>
