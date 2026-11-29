This set of endpoints manages workload templates used to define reusable workload configurations across various workload types in the NVIDIA Run:ai platform.
Templates help standardize workload definitions for consistent submission and resource usage across projects and users. Researchers can submit a workload from a saved template or adjust the values before submission.
For further information see, [Workload Templates](/run-ai/self-hosted/documentation/workloads-in-nvidia-run-ai/workload-templates).

Use the Workload Templates endpoints to create, list, count, retrieve, update, and delete templates.

The endpoints are grouped as follows:

* **Templates by Type** - Create, list, and retrieve templates for workspaces, trainings, distributed trainings, and inferences, and delete them. For workspace, training, and distributed training templates, you can also update them with patch or full update requests.
* **Template Names** - Check whether a template name is available under a given scope.
