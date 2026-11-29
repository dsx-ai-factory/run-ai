Use a ConfigMap as a data source location for data sets that are relevant to the workload being submitted.
A ConfigMap data source is an NVIDIA Run:ai abstraction for the Kubernetes ConfigMap concept. It is used mainly for non-confidential data that is mounted on the workload container, usually as key-value pairs such as environment variables and command-line arguments. ConfigMaps must be created on the cluster before they are used within NVIDIA Run:ai.

For further information see, [Data Sources](/run-ai/self-hosted/documentation/workloads-in-nvidia-run-ai/assets/datasources).

Use the ConfigMap endpoints to create, list, retrieve, update, and delete ConfigMap data sources.
