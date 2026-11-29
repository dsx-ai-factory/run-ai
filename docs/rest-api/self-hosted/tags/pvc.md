Use a PVC as a data source location for data sets that are relevant to the workload being submitted.
A PVC data source is based on a Kubernetes Persistent Volume Claim, which requests storage of a specific size and access mode in the cluster. The data stays consistent and accessible across scopes and workloads, beyond the lifecycle of individual pods.

For further information see, [Data Sources](/run-ai/self-hosted/documentation/workloads-in-nvidia-run-ai/assets/datasources).

Use the PVC endpoints to create, list, retrieve, update, and delete PVC data sources, and to retrieve the history of a PVC data source, including its events.
