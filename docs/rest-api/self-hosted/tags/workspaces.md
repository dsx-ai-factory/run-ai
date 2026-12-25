A Workspace is a simplified tool for researchers to conduct experiments, build AI models, access standard MLOps tools, and collaborate with their peers.
Workspaces abstract complex concepts related to running containerized workloads in a Kubernetes environment and are built from predefined setups that include
networking, storage, secrets and other resources. All the setup and configuration for the research, including container
images, data sets, resource requests, and all tools, is included in a single place.
It answers the research needs while ensuring infrastructure owners keep control and allocation efficiency.
A workspace is associated with a specific NVIDIA Run:ai project and you can have multiple workspaces under a specific project.
By default, workspaces have High priority and are non-preemptible, so they run strictly within the project's deserved quota.
For further information see, [Workspaces](/run-ai/self-hosted/documentation/workloads-in-nvidia-run-ai/using-workspaces/running-workspace).

Use the Workspaces endpoints to create, retrieve, and delete workspaces, and to suspend and resume them.
