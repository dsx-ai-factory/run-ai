Projects implement resource allocation policies and create segregation between different initiatives. A Project can represent a team, an individual, or an initiative that shares resources or has a specific resources budget (quota).
A Project can have its own GPU and CPU quotas, scheduling rules, and permissions, and can be grouped under a Department. Projects are manifested as Kubernetes namespaces.
For further information see, [Projects](/run-ai/self-hosted/documentation/platform-management/manage-ai-initiatives/organization/projects).

Use the Projects endpoints to create, list, retrieve, update, delete, and count projects.

The endpoints are grouped as follows:

* **Resources** - Update the resources of a project, or patch only the node pools included in the request while the other node pools stay unchanged. You can also list and count the node pool resources of projects, and patch node pool resource quotas for multiple projects in a single batch request.
* **Telemetry and Metrics** - Retrieve telemetry for projects, and retrieve metrics data for a single project for use in reporting and analysis tools. The metrics include the input and output token totals of the project's vLLM workloads for a period you choose. Refer to [vLLM token usage metrics via API](/run-ai/self-hosted/reference/rest-api/api-guides/vllm-token-usage-metrics-via-api).
