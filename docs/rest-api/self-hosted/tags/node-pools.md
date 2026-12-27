Node pools assist in managing heterogeneous resources effectively.
A node pool is a set of nodes grouped into a bucket of resources using a predefined (for example, GPU-Type) or
administrator-defined label (for example, key & value). Typically, the grouped nodes share a common feature or property, such as GPU type or another hardware capability.
Each node pool has its own Scheduler instance, and workloads submitted to a node pool are scheduled by that instance.
For further information see, [Node Pools](/run-ai/self-hosted/documentation/platform-management/manage-ai-initiatives/resources/node-pools).

Use the Node Pools endpoints to create, list, retrieve, update, patch, delete, and count node pools.

The endpoints are grouped as follows:

* **Minimal Data** - Return only the essential node pool data needed for common operations, such as workload submission.
* **Metrics** - Retrieve metrics data for a node pool.
