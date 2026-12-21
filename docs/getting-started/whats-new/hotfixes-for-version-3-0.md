# Hotfixes for Version 3.0

This section provides details on all hotfixes available for version 3.0. Hotfixes are critical updates released between our major and minor versions to address specific issues or vulnerabilities. These updates ensure the system remains secure, stable, and optimized without requiring a full version upgrade.

<Note>

**Note**

The versions listed on this page are the versions published in [NGC](https://catalog.ngc.nvidia.com/orgs/nvidia/runai-oss/collections/runai/-). For the full list of changes in every release, see the [changelog](https://github.com/dsx-ai-factory/run-ai/releases).

</Note>

<table><thead><tr><th width="113">Version</th><th width="130">Date (MM/DD/YYYY)</th><th width="100">Issue #</th><th>Description</th></tr></thead><tbody>
<tr><td>3.0.32</td><td>12/20/2026</td><td>N/A</td><td>Fixed an issue where an upgraded cluster kept a stale <code>RunaiConfig</code> owner reference on the <code>runai</code> Prometheus.</td></tr>
<tr><td>3.0.32</td><td>12/20/2026</td><td>N/A</td><td>Fixed an issue where a termination grace period of zero was not preserved when copying workloads, editing distributed workloads, or using workload templates.</td></tr>
<tr><td>3.0.32</td><td>12/20/2026</td><td>N/A</td><td>Fixed an issue where the air-gap image lock listed <code>wait-ubi-minimal</code> only under the cluster, so the control plane readiness init containers pulled it from <code>registry.access.redhat.com</code> instead of the mirror.</td></tr>
<tr><td>3.0.32</td><td>12/20/2026</td><td>#7856</td><td>Fixed an issue where <code>installer airgap load</code> did not point the four gpu-fractioning images at the target registry, so air-gapped clusters still pulled them from <code>ghcr.io</code>.</td></tr>
<tr><td>3.0.32</td><td>12/20/2026</td><td>N/A</td><td>Fixed an issue where pod creation was blocked after an upgrade because the admission Service name changed while the old TLS certificate was reused.</td></tr>
<tr><td>3.0.32</td><td>12/20/2026</td><td>N/A</td><td>Fixed an issue where NIM recording rules returned no data for workloads that expose <code>vllm:</code>-prefixed metrics.</td></tr>
<tr><td>3.0.32</td><td>12/20/2026</td><td>N/A</td><td>Fixed an issue where the custom CA Secret was not created in the <code>openshift-monitoring</code> namespace when installing on OpenShift.</td></tr>
<tr><td>3.0.32</td><td>12/20/2026</td><td>N/A</td><td>Fixed a security vulnerability related to GHSA-j6qf-3m9c-vwj3.</td></tr>
<tr><td>3.0.32</td><td>12/20/2026</td><td>N/A</td><td>Fixed a security vulnerability related to GHSA-2hw4-c9m4-f2fj.</td></tr>
<tr><td>3.0.32</td><td>12/20/2026</td><td>N/A</td><td>Fixed security vulnerabilities related to CVE-2026-144292 and CVE-2026-140391.</td></tr>
<tr><td>3.0.30</td><td>12/14/2026</td><td>N/A</td><td>Fixed an issue where large, NaN, or infinite values in report CSV exports were written as incorrect numbers.</td></tr>
<tr><td>3.0.30</td><td>12/14/2026</td><td>N/A</td><td>Fixed an issue where a workload spanning several node pools was reported under an arbitrary node pool, so its GPU allocation could read 0.</td></tr>
<tr><td>3.0.30</td><td>12/14/2026</td><td>N/A</td><td>Fixed an issue where a Deployment-based workload showed the Running status before the Deployment was available.</td></tr>
<tr><td>3.0.30</td><td>12/14/2026</td><td>N/A</td><td>Fixed a security vulnerability related to CVE-2026-106104.</td></tr>
<tr><td>3.0.30</td><td>12/14/2026</td><td>N/A</td><td>Fixed security vulnerabilities related to CVE-2026-116587 and GHSA-mgcc-cww5-fp2q.</td></tr>
<tr><td>3.0.30</td><td>12/14/2026</td><td>N/A</td><td>Fixed a security vulnerability related to CVE-2026-63209.</td></tr>
<tr><td>3.0.29</td><td>12/13/2026</td><td>N/A</td><td>Fixed an issue where the Prometheus monitored-namespaces list was rebuilt in a different order on every reconcile, so the Prometheus resource was rewritten on every pass.</td></tr>
<tr><td>3.0.28</td><td>12/08/2026</td><td>N/A</td><td>Fixed an issue where standard inference workloads ignored the large shared memory request and did not get a memory-backed <code>/dev/shm</code> mount.</td></tr>
<tr><td>3.0.28</td><td>12/08/2026</td><td>N/A</td><td>Fixed an issue where GPUs assigned to fractional workloads appeared as free on the Nodes page.</td></tr>
<tr><td>3.0.28</td><td>12/08/2026</td><td>#6237</td><td>Fixed an issue where inference workloads showed a generic readiness timeout in their status instead of the container failure reason reported by the latest Knative revision.</td></tr>
<tr><td>3.0.28</td><td>12/08/2026</td><td>#5430</td><td>Fixed an issue where an access rule whose role has no Kubernetes permissions stayed <code>NotReady</code> on the cluster with a "clusterrole not found" message.</td></tr>
<tr><td>3.0.28</td><td>12/08/2026</td><td>N/A</td><td>Fixed a security vulnerability related to CVE-2026-116804.</td></tr>
<tr><td>3.0.28</td><td>12/08/2026</td><td>N/A</td><td>Fixed a security vulnerability related to GHSA-637c-6jxx-4rwm.</td></tr>
<tr><td>3.0.28</td><td>12/08/2026</td><td>N/A</td><td>Fixed a security vulnerability related to GHSA-mgcc-cww5-fp2q.</td></tr>
<tr><td>3.0.28</td><td>12/08/2026</td><td>N/A</td><td>Fixed a security vulnerability related to GO-2026-6860.</td></tr>
<tr><td>3.0.28</td><td>12/08/2026</td><td>N/A</td><td>Fixed a security vulnerability related to GO-2026-6888.</td></tr>
<tr><td>3.0.26</td><td>11/17/2026</td><td>#2683</td><td>Fixed an issue where the guided installer installed <code>kube-prometheus-stack</code> 76.2.0 by default, which is below the minimum supported version for 3.0 (88.6.5). The default is now 92.7.0.</td></tr>
<tr><td>3.0.26</td><td>11/17/2026</td><td>#5205</td><td>Fixed an issue where images from the NGC catalog could be selected without an NGC API key credential.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>#3239</td><td>Fixed an issue where the Prerequisites guide link did not appear in the Missing prerequisites and GPU fractions tooltips.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>#3444</td><td>Fixed an issue where distributed workload submission failed with a Bad Gateway error when the policy set defaults for only the worker or only the master.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>#3230</td><td>Fixed an issue where custom labels were not applied to the pod templates of Workspace and Training workloads.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>#3743</td><td>Fixed an issue where <code>runai training exec</code> closed after about five seconds without output and returned exit code 0, instead of staying connected until the configured idle timeout.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>#3753</td><td>Fixed an issue where the workloads helper crashed when pod metrics were missing labels.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>#3769</td><td>Fixed an issue where the unused <code>admin-cli</code> authentication client was enabled in tenant realms.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>#3221</td><td>Fixed an issue where a workload with a GPU memory request equal to its limit was never admitted and no pod was created.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>#4556</td><td>Fixed an issue where requests to the Keycloak Admin API were rejected with a 401 Unauthorized error when the admin client did not have the <code>kc-admin-api</code> scope.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>#4372</td><td>Fixed several issues on the overview dashboard, including widget links that returned no rows, fractional-GPU idle workloads that were hidden, and CSV exports that returned cluster-wide data when a node pool was selected.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>#4539</td><td>Fixed an issue where filtering workloads by node pool matched only the first node pool of a workload running in several node pools.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>#4747</td><td>Fixed an issue where the External (public access) option was not offered for inference workloads on clusters where Knative Serving uses the Gateway API networking layer without Kourier.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>#4738</td><td>Fixed an issue where Dynamo workloads got stuck when MNNVL did not detect their GPU resources.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>N/A</td><td>Fixed an issue where NIM workloads submitted with autoscaling failed admission on NIM operator 3.1.x.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>N/A</td><td>Fixed an issue where GPU fractions reported <code>GPUOperatorVersionUnsupported</code> on clusters with OLM and no NVIDIA GPU Operator installed.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>N/A</td><td>Fixed an issue where NUMA node details stayed outdated after the NUMA-aware scheduling setting of a node pool was changed.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>N/A</td><td>Fixed an issue where the in-quota and over-quota GPU hours metrics returned incorrect values for a cluster.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>N/A</td><td>Fixed an issue where the preempted pods count metric returned fractional values instead of whole numbers.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>N/A</td><td>Fixed an issue where the authentication client allowed direct password login.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>N/A</td><td>Fixed an issue where a project policy could not override a rule defined by the system policy when a tenant, cluster, or department policy existed between them.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>N/A</td><td>Fixed an issue where MPI v2beta1 launcher and worker pods were not associated with the correct workload components.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>N/A</td><td>Fixed an issue where the CLI install dialog showed no command for a connected cluster in the Missing prerequisites state.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>N/A</td><td>Fixed a security vulnerability related to CVE-2026-111943 with severity HIGH.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>N/A</td><td>Fixed an issue where a deleted external workload could reappear after a late sync update.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>N/A</td><td>Fixed an issue where applications using S3 sidecars started before the S3 mount was ready.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>N/A</td><td>Fixed a security vulnerability related to CVE-2026-111755 with severity HIGH.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>N/A</td><td>Fixed a security vulnerability related to CVE-2026-63209 with severity HIGH.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>N/A</td><td>Fixed an issue where access rules synchronization to the cluster stopped working for a role that was renamed during the upgrade.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>N/A</td><td>Fixed an issue where KServe workloads in Standard (RawDeployment) mode remained in the Creating status.</td></tr>
<tr><td>3.0.24</td><td>11/15/2026</td><td>N/A</td><td>Fixed an issue where the department list did not return the default node pools of each department.</td></tr>
</tbody></table>
