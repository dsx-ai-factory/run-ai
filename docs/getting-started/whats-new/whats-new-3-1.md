# What's New in Version 3.1

The NVIDIA Run:ai v3.1 what's new provides a detailed summary of the latest features, enhancements, and updates introduced in this version. It serves as a guide to help you understand the new capabilities and how to leverage them for improved workload management, resource optimization, and more.

<Note>

**Note**

For a complete list of deprecated features, APIs, and capabilities, see [Deprecation Notifications](deprecation-notifications.md).

</Note>

## Feature Life Cycle

NVIDIA Run:ai uses life cycle labels to indicate the maturity and stability of features across releases:

* <Badge intent="success" minimal outlined>Experimental</Badge> - This feature is in early development. It may not be stable and could be removed or changed significantly in future versions. Use with caution.
* <Badge intent="warning" minimal outlined>Beta</Badge> - This feature is still being developed for official release in a future version and may have some limitations. Use with caution.
* <Badge intent="note" minimal outlined>Legacy</Badge> - This feature is scheduled to be removed in future versions. We recommend using alternatives if available. Use only if necessary.

## AI Workloads and Applications

### Workloads and Scheduling

* **Workloads v2 API enhancements** - The [Workloads v2](api:main-api:POST/api/v2/workloads) API supports PersistentVolumeClaims, networking, and user credentials as part of the workload submission, so you can create and manage these resources together with the workload. <Badge intent="tip" minimal outlined>From cluster v3.0 onward</Badge>
  * **PersistentVolumeClaims (PVCs)** - Create PersistentVolumeClaims as part of the workload definition, so workloads can provision and use storage without a pre-existing PVC. You can also delete the PVCs that the workload owns when the workload completes.
  * **Networking** - Expose workload endpoints outside the cluster through a Kubernetes Ingress, OpenShift Route, or Gateway API HTTPRoute. You can create a Service for the workload or reference an existing Service, for example a Service that the workload creates on its own. To control who can call an endpoint, add authorization for any signed-in NVIDIA Run:ai user, for listed users or service accounts, or for members of listed groups. NVIDIA Run:ai places an authentication proxy in front of the Service, so browser users sign in to NVIDIA Run:ai and scripts call the endpoint with an NVIDIA Run:ai access token. Networking is set when you submit the workload. Refer to [Exposing a Workload Endpoint with Authorization](../../tutorials/inference-tutorials/workload-endpoint-authorization.md) for more details.
  * **User credentials** - Reference user credentials from the workload definition by name, without exposing secret values in the workload manifest.
