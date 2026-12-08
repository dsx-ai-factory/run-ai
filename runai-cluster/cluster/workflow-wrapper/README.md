# Workflow wrapper

A static Go executable for workflow task pods. It prints a hello
message and, when given a command, replaces itself with that command. With
`--install <destination>`, it copies itself into a shared pod volume so that an
unmodified application image can execute it.

This establishes the image build and delivery mechanism. It does not implement
supervision, barriers, retry decisions, exit-code mapping, or S3 handling, and
is not installed into workloads automatically.

## Build and verify

```bash
make build test lint validate
```

The shared Go build targets produce both `bin/workflow-wrapper-amd64` and
`bin/workflow-wrapper-arm64`. The Dockerfile selects the binary using
`TARGETARCH`; Go's runtime is linked into each executable. The final image
contains no Go compiler, shell, or package manager.

```bash
docker buildx build --platform linux/amd64,linux/arm64 \
  --tag registry.example.com/your-project/workflow-wrapper:your-version --push .
```

Run this from the service directory after building the binaries. Docker handles
registry authentication. This example does not configure a default publishing
destination.

## Local build (local-dev.sh)

`local-dev.sh` does not include `workflow-wrapper` in `RC_GO_SERVICES`, so it
does not build or deploy this image. To build a local image manually:

```bash
make build
docker build -t runai-local/workflow-wrapper:0.0.0-dev .
```

The tag above is for this manual build. It does not install the image into
workloads or enable injection.

## CI integration

`artifact-metadata.json` registers a cluster container artifact. The existing
private CI selects the repository and version from the runai-cluster package
configuration: lab for PRs, test for main-branch builds, staging for release
branch builds, and preprod for tags. Promotion remains controlled by the
existing release workflow. The shared publisher builds both image platforms
and emits SBOM and provenance attestations.

The make stage caches `bin/`; the publishing stage restores those binaries.
The generic container policy check is skipped for this scratch-based executable,
as for the init-ca image. Go tests, lint, formatting, and vulnerability checks
still apply. The scratch image includes the project and Go license notices.

## Deployment image contract

The cluster's existing RunaiConfig API owns the wrapper image configuration:
`spec.workflow-wrapper.image`. Set it through `clusterConfig.workflow-wrapper.image`
for a control-plane-managed cluster, or through
`runai-operator.config.workflow-wrapper.image` when the chart creates RunaiConfig.
It uses the standard `common.Image` fields and defaulting: the cluster registry,
image name `workflow-wrapper`, the operator's release version, and optional digest
overrides. Air-gapped installations can override registry and name.

```yaml
clusterConfig:
  workflow-wrapper:
    image:
      registry: registry.example.com/runai
      name: workflow-wrapper
      tag: your-release-version
      digest: sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
```

The image follows the existing git-sync/goofys reporting path. The operator
resolves the configured image into `runai-public.configuration.workflowWrapperImage`.
Cluster-sync reports it as `status.config.workflowWrapperImage` through
cluster-service. The control-plane composer exposes the target cluster's value
through `ClusterStorageConfig.WorkflowWrapperImage()`. Mirror and digest overrides
are preserved; an older cluster that does not report the image leaves it empty,
without a control-plane image fallback. No database migration is required because
reported configuration is stored in the existing JSONB status.

Current workflow composition does not call this getter or add wrapper init
containers. The reported image is available for the future task installer;
this change establishes its image-selection contract only.

The shared `common.Image` type also exposes `pullPolicy` in the CRD. As with
git-sync and the S3 filesystem image, this reporting path carries only the image
reference; it does not propagate `pullPolicy` to the control-plane composer.
The CRD field alone therefore does not provide a workflow pull-policy override.

Configuring or reporting this field does not enable injection or change submitted
workflows. The workflow injector is intentionally not connected yet; when added,
it must consume this per-cluster configuration. There is no separate workflow
image setting for users and no runtime dependency on an image inventory file.
The installer interface is `--install <destination>`; command handoff accepts
`-- <command> [args...]`. The wrapper still only prints hello and executes the
application; execution coordination and storage behavior remain future work.

Integration tests consume the image built by the normal pipeline. An image
inventory written by a test is a diagnostic artifact, not runtime configuration.
