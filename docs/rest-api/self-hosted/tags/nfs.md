Use NFS as a data source location for data sets that are relevant to the workload being submitted.
An NFS data source is mapped directly to a Kubernetes Network File System (NFS) volume, which shares storage in the cluster among different pods. The content of the volume is preserved outside the lifecycle of a single pod, and multiple workloads under various scopes can mount it.

For further information see, [Data Sources](/run-ai/self-hosted/documentation/workloads-in-nvidia-run-ai/assets/datasources).

Use the NFS endpoints to create, list, retrieve, update, and delete NFS data sources.
