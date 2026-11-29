Nodes are worker machines in Kubernetes and may be either a virtual or a physical machine, depending on the cluster.
Each Node is managed by the NVIDIA Run:ai control plane. NVIDIA Run:ai discovers nodes automatically, and the NVIDIA Run:ai Scheduler can use each discovered node for scheduling workloads. You cannot create additional nodes, or edit or delete existing nodes.
For further information see, [Nodes](/run-ai/self-hosted/documentation/platform-management/manage-ai-initiatives/resources/nodes).

Use the Nodes endpoints to list, retrieve, and count nodes across all the Kubernetes clusters of the tenant, and to count the nodes of a specific cluster.

## Node Telemetry and Metrics

Retrieve node telemetry data, and retrieve metrics data for a single node, for use in analysis applications.
