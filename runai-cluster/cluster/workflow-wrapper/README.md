# Workflow wrapper

A static Go executable and container artifact owned by the **viper Team** (see
[artifact metadata](artifact-metadata.json)). It provides the workflow wrapper's
image build, delivery and configuration infrastructure. It runs the supplied
application command as a child process and exits with the command's exit code.

## Contents

- [Overview](#overview)
- [Repository layout](#repository-layout)
- [Building and running](#building-and-running)
- [Testing](#testing)
- [Configuration](#configuration)
- [CI integration](#ci-integration)
- [Shared Make targets](#shared-make-targets)

## Overview

The executable installs itself with `--install <destination>` or runs an
application using the task's explicit command or the image defaults (see
[Configuration](#configuration)). The installer creates the destination's
parent directory and makes the installed file executable with mode `0755`,
including when it replaces an existing file.

With `--input <path>`, once for each of the task's inputs, the installer then
prepares the inputs. It creates the folder of each input, which Argo doesn't
create when the input's task wrote nothing. It then makes the inputs readable
by all users, as `chmod -R a+rX` does, since Argo downloads them readable only
by root. Only read permission is added, and execute permission to folders and to
files that a user can already execute, so the inputs stay read-only. Symbolic
links aren't followed, and each input is opened as an `os.Root`, so nothing
outside of the inputs changes.

Native workflow submission installs the cluster-reported wrapper into each
application task's shared volume and invokes it with the task's command and
arguments. The wrapper runs the application as a child process with the same
standard streams, environment and working directory, and keeps running until the
application ends. Like Argo's emissary, it runs the application in a process
group of its own, catches every signal and forwards each one, except `SIGCHLD`
and `SIGURG`, to the application's group. Under a terminal, the application
stays in the wrapper's group, which gets each signal directly.

The wrapper maps the application's exit code to an action: `COMPLETE` for 0 or
a code in `--complete`, `RESCHEDULE` for a code in `--reschedule`, and `FAIL`
for any other code. A stop signal (`SIGTERM`, `SIGINT`, `SIGHUP` or `SIGQUIT`)
received while the application runs makes the action `RESCHEDULE`, whatever the
exit code. With `--exit-markers-dir`, the wrapper writes its exit markers to
that folder: `<code>:<action>[:<tasks>[:<cause>]]` to `exit-code`, and an empty
`dont-reschedule` for every action but `RESCHEDULE`. The code is empty when the
application didn't run, and a task that its group rescheduled also gets the
tasks that caused it (see [Groups](#groups)).
It exits with the application's exit code on `FAIL`, and with 0 otherwise. The
exit code is 128 plus the signal number when a signal killed the application.

With `--retries <n>`, the wrapper retries the task itself, rather than Argo.
On a `RESCHEDULE` exit code, it runs the application again in the same
container, up to `<n>` times, and logs each run to standard error, in the
format of Argo's lines in the container's log, marked with `runai=true`. Once it runs
out of retries, the action is `FAIL`, and the wrapper adds the number of retries
to the container's termination message, which Argo adds to the task's message,
as in `Error (exit code 5): after 3 retries`. A stop signal never runs the application
again; it is still a `RESCHEDULE`, but the wrapper exits with 0 and writes
`dont-reschedule` for every action, since Argo doesn't retry the task.
It implements no S3 logic.

### Groups

With `--group-port <port>`, the wrappers of a group's tasks reach each other on
that port, and `--group-peers` are the DNS names of the group's other tasks,
separated by commas. The composer passes them only to the tasks of a group of
several tasks that has a synchronized start, or that has no leader and whose
tasks have a retry. The wrapper first listens on the port, on every address,
and fails the task with `the group's port <port> is already in use` when
another container of the pod holds it. Every message carries the group's
attempt, Argo's node name up to its last dot, such as `wf.hil(1)`, so that a
task's pod of the group's previous attempt, which can still be stopping, doesn't
pass for the task. A message of another attempt gets `NO`.

With `--sync-timeout <seconds>`, the wrapper holds back the application's first
run until it knows that every other task of the group is up: the task answered
its `HELLO <attempt> <task>`, or sent its own. It says `HELLO` about every second
to each address of every task that it doesn't know yet. Once the timeout passes,
it reschedules the task without running the application, with
`:RESCHEDULE:<tasks>:timeout`, where `<tasks>` are the tasks that didn't answer,
separated by commas. A stop signal at the barrier reschedules the task with
`:RESCHEDULE`.

With `--stop-group`, the group's tasks stop each other, so that Argo restarts the
group right away rather than once its other tasks end. Once the task is
rescheduled, or gets a stop signal, the wrapper sends `STOP <attempt> <task>
<reason>` to every address of every other task, with the reason `rescheduled` or
`stopped`, and waits up to 5 seconds for the answers. A `STOP` stops the
application with `SIGTERM`, and kills it with `SIGKILL` once the pod's
termination grace period passes. The task is then rescheduled with
`<code>:RESCHEDULE:<task>`, followed by `:stopped` for the reason `stopped`,
where `<task>` is the task that sent the `STOP`; a `STOP` at the barrier gives
the same record with an empty code. A task that is already ending, since it got
a `STOP` or a stop signal, was rescheduled, or its application ended, ignores a
`STOP`, so a `STOP` is never forwarded. Without `--stop-group`, a `STOP` gets
`NO`.

## Repository layout

```text
workflow-wrapper/
├── cmd/
│   ├── main.go                 # Installer and application runner
│   ├── main_test.go            # Installer and command-line tests
│   ├── environment_test.go     # Image command and injection tests
│   ├── group.go                # Group port, synchronized start and group stop
│   └── group_test.go           # Group tests between wrapper processes
├── bin/                       # Generated Linux binaries; ignored by Git
├── licenses/                  # Apache and Go license notices
├── artifact-metadata.json     # CI artifact registration and owning team
├── Dockerfile                 # Scratch image with the selected binary
├── Makefile                   # Service targets and shared includes
├── go.mod                     # Go version and dependencies
├── go.sum                     # Dependency checksums
├── NOTICE                     # Image attribution
├── CLAUDE.md                  # Agent build guidance
├── .dockerignore              # Container build context exclusions
└── .gitignore                 # Generated artifact exclusions
```

## Building and running

Run commands from this directory. Container-backed build, test and lint targets
require Docker; the builder Go version comes from [go.mod](go.mod). Direct local
Go commands require that version installed on the host.

The [Makefile](Makefile) includes the repository's
[shared build targets](../../../build/makefile/index.mk). These are the targets
used for this artifact:

| Target | Description |
| --- | --- |
| `make build`, `make build-go` | Build both static Linux binaries: `bin/workflow-wrapper-amd64` and `bin/workflow-wrapper-arm64`, with Go's runtime linked into each executable. |
| `make build-go-amd` | Build the Linux AMD64 binary. The architecture override applies only to this target. |
| `make build-go-arm` | Build the Linux ARM64 binary. |
| `make lint`, `make lint-go` | Run the configured cluster Go linter through Docker. |
| `make format`, `make format-go` | Format Go source through the shared Go container. |
| `make help` | Display shared targets carrying help comments. The tables here also cover targets without help comments. |

The [Dockerfile](Dockerfile) packages the prebuilt executable; it does not compile
Go. It starts from `scratch`, uses `TARGETARCH` to select a binary, includes
license notices, and runs as user/group `65532:65532`. The final image has no Go
compiler, shell or package manager.

### Local build (local-dev.sh)

[local-dev.sh](../../../local-dev.sh) does not include `workflow-wrapper` in
`RC_GO_SERVICES`, so it has no automatic build, deployment or image tag for this
artifact. A separate manual local build is:

```bash
make build
docker build -t runai-local/workflow-wrapper:0.0.0-dev .
docker run --rm runai-local/workflow-wrapper:0.0.0-dev
```

Docker selects `TARGETARCH` for the target platform. To build a particular
platform, pass `--platform linux/amd64` or `--platform linux/arm64`. The local tag
above is only for manual use; building it does not deploy or enable injection.

To package and publish both platforms manually after building both binaries:

```bash
docker buildx build --platform linux/amd64,linux/arm64 \
  --tag registry.example.com/your-project/workflow-wrapper:your-version --push .
```

This example requires registry authentication and an explicit destination; it
does not change the normal CI publishing destination.

## Testing

| Target | Description |
| --- | --- |
| `make test`, `make test-go` | Run the Go tests through a Linux Go container on the host CPU architecture, with the shared coverage settings. |
| `make test-dev` | Run `go test ./cmd/...` directly on the host. |
| `make validate` | Check Go formatting and whitespace, plus the shared client/package import, replacement and development-version rules. |

Installer tests compare the copied executable's contents and permissions for
both a new destination and an existing non-executable file. Input tests check
the folder of a missing input, the modes of folders and files that only their
owner could read, and a symbolic link that isn't followed. Process tests check
the greeting without a command, application output and arguments, exit status,
an application killed by a signal, the actions and exit markers of exit codes,
signals forwarded from the wrapper's process group, a stop signal as
`RESCHEDULE`, the runs and the exit markers of `--retries`, an application
that signals its own group, inherited environment
and working directory, and invalid options and installer arguments. Group tests
run several wrappers on loopback addresses, IPv4 and IPv6, and check the
barrier, its timeout, messages of another attempt, the `STOP`s that the wrapper
sends and gets, the kill once the grace period passes, and a port in use. These
tests need no Kubernetes cluster or backing services.

The normal service checks are:

```bash
make build test lint validate
```

The separate CI integration gate consumes the normally published image and
checks architecture-specific binary delivery, hello-world execution and Argo
admission compatibility with test fixtures. It does not enable production
workflow injection.

## Configuration

The executable reads no configuration file. For a native task without an explicit
command, the composer sets `RUNAI_WRAPPER_OPTIONS` to a JSON array of wrapper options,
for example `["--complete","7","--exit-markers-dir","/runai"]`. When this variable
is present, the wrapper passes all process arguments to the application.
Otherwise it parses wrapper options from the command line. The composer
reserves this variable against task overrides.

When a task omits `command`, the composer labels its pod `run.ai/task-wrapper: "true"`.
Argo resolves the image's `ENTRYPOINT` and places it after `argoexec emissary ... --`.
The task's `args` override the image's `CMD`. If the image has no `ENTRYPOINT`,
the first element of the effective arguments supplies the executable.

The pod admission webhook inserts `/runai/bin/runai-wrapper` after the separator,
preserves the arguments and sets `run.ai/task-wrapper-injected: "true"`. It rejects
a pod with no resolved executable. The init container reads the annotation through
the downward API as `RUNAI_WRAPPER_INJECTED`. The `--require-pod-injection` flag
makes initialization fail if the webhook skipped injection or the installer is
too old to recognize the flag.

For native workflows without an explicit command, Run:ai's anyworkload-controller
prepares Argo's access to the Workflow's `imagePullSecrets` after materializing
personal credentials and before creating the Workflow. It grants the configured
trusted Argo controller only `get` on those named registry Secrets in the project
namespace. Personal credential copies must belong to the same WorkloadRunner.
Explicit-command workflows receive no additional grant.

Each WorkloadRunner owns its Role and RoleBinding, so workflows sharing a
credential keep independent grants. Reconciliation removes obsolete references,
updates the controller identity, and revokes access when the Workflow finishes.
Deleting the WorkloadRunner also garbage-collects its grants. The cluster chart
must be upgraded with the controller to supply its project-scoped RBAC management
permissions. Independently submitted Argo workflows are not granted access by
this integration.

The wrapper reads the following environment variables.

| Variable | Source | When it is read | Default |
| --- | --- | --- | --- |
| `RUNAI_WRAPPER_OPTIONS` | JSON array of wrapper options set by the composer for tasks without a command. | At startup, before parsing the application invocation. | Unset: parse wrapper options from the command line. A present value must be a nonempty array containing only valid wrapper options. |
| `RUNAI_WRAPPER_INJECTED` | The pod's `run.ai/task-wrapper-injected` annotation, supplied to the init container through the downward API. | When installing with `--require-pod-injection`. | Unset or any value other than `true`: reject installation when injection is required. Ignored without that flag. |
| `RUNAI_ARGO_NODE_NAME` | Argo's node name of the task's pod, such as `wf.hil(1).sim`. The composer sets it from the pod's `workflows.argoproj.io/node-name` annotation. | At start, before the wrapper listens on the group's port. | None. When it is unset, or isn't a group's attempt and a task separated by a dot, the task is a `FAIL` with code 1. |
| `ARGO_TERMINATION_GRACE_PERIOD_SECONDS` | The pod's termination grace period. Argo sets it on the pod's containers when the pod has one. | When a `STOP` stops the application, to time the `SIGKILL` that follows the `SIGTERM`. | 30 seconds, Kubernetes' default, when it is unset or isn't a whole number of 0 or more. |

The following command-line forms apply when `RUNAI_WRAPPER_OPTIONS` is unset.

| Invocation | Behavior |
| --- | --- |
| No arguments | Print hello with the platform and Go version to standard output, then exit with code 0. |
| `[--complete <codes>] [--reschedule <codes>] [--exit-markers-dir <dir>] [--retries <n>] [--group-port <port> [--group-peers <names>] [--sync-timeout <seconds>] [--stop-group]] -- <command> <args...>` | Resolve the command using `PATH`, run it as a child process, map its exit code to an action, write the exit markers to `--exit-markers-dir`, and exit with the exit code on `FAIL` or with 0 otherwise. `<codes>` are exit codes and ranges of them, separated by commas, such as `0-2,5`. `--retries` runs the command again on a `RESCHEDULE` exit code, up to `<n>` times (see [Overview](#overview)). The group options require `--group-port` (see [Groups](#groups)). Lookup or start errors, and a group port that can't be listened on, are a `FAIL` with code 1; invalid options exit with code 1 without exit markers. |
| `--install <destination> [--require-command-handover] [--require-pod-injection] [--input <path> ...]` | Copy this executable to a writable destination, creating its parent directory and setting mode `0755`. `--require-command-handover` verifies installer support for application execution. `--require-pod-injection` requires the webhook confirmation. Each `--input` takes an absolute path, whose folder the installer then creates and makes readable by all users (see [Overview](#overview)). Invalid arguments, installation errors and errors preparing an input exit with code 1. |

### Deployment image contract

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

Native workflow composition uses this getter for a `runai-init` container in
each application task. It copies the wrapper into an `emptyDir` mounted at
`/runai`. For an explicit command, the main container invokes
`/runai/bin/runai-wrapper` with the wrapper options, `--`, the original command
and its arguments. For an omitted command, the wrapper reads the same options
from `RUNAI_WRAPPER_OPTIONS`. These include `--exit-markers-dir /runai`, the
task's `successExitCodes` as `--complete` and its `retry.onExitCodes` as
`--reschedule`. The task's outputs `runai-exit-code` and `runai-dont-reschedule`
read the exit markers, and a single-task group with a `retry.limit` above 0
retries its task with `retryPolicy: OnError`. A group of several tasks retries
as a whole instead, with the leader's `retry.limit`, or the sum of its tasks'
limits without a leader. In a group with a leader, each other task also gets
`--retries` with its `retry.limit`, or 0 without one. The tasks of a group of
several tasks that has a synchronized start, or that has no leader and whose
tasks have a retry, also get `--group-port` with the group's `groupPort`, or
9900, and `--group-peers`; with a synchronized start, `--sync-timeout` with its
`timeoutSeconds`, or 600; and without a leader, when its tasks have a retry,
`--stop-group`. Those tasks also get `RUNAI_ARGO_NODE_NAME`.
The installer runs as the image's
non-root user, since the `emptyDir` is writable by all users; the application's
configured security context is preserved. A task with S3 inputs also passes
`--input` with the path of each input, and its `runai-init` mounts the volumes
of the inputs' folders and runs as root (user 0), still without capabilities,
to change the files that Argo's init container downloaded as root. Argo's init
container always runs first. A cluster that forbids root containers rejects the
pod of such a task.
Submission returns 503 if the cluster has not reported a wrapper image. There
is no control-plane image fallback.

The shared `common.Image` type also exposes `pullPolicy` in the CRD. As with
git-sync and the S3 filesystem image, this reporting path carries only the image
reference; it does not propagate `pullPolicy` to the control-plane composer.
The CRD field alone therefore does not provide a workflow pull-policy override.

The native API accepts an omitted `command` and rejects an explicit command
that parses to an empty executable. Generic YAML submission is unchanged and
must supply its own wrapper configuration if desired. Existing workflow image
pull secrets also apply to the init container. The wrapper image must be pullable
with those credentials or through the cluster's standard registry access.
The cluster-reported image must contain
the command-handover implementation. The composer passes
`--require-command-handover` to the installer so older hello-world images fail
initialization instead of reporting success without running the application.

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

Integration tests consume the image built by the normal pipeline. An image
inventory written by a test is a diagnostic artifact, not runtime configuration.

## Shared Make targets

The targets below are inherited from the shared includes, not additional wrapper
features. The wrapper has no OpenAPI spec, generated client, JavaScript package,
mock configuration or Kubernetes controller test suite. Those generic helpers
require inputs and tooling this module does not provide; use the service build
and test commands above for normal development.

### Build and maintenance helpers

| Target | Description |
| --- | --- |
| `make docker-build-generic` | Build and load the configured AMD64 container image with the shared Buildx/SBOM/provenance flags; requires its prebuilt binary. |
| `make docker-push-generic` | Push `DOCKER_IMAGE_NAME` to the configured registry. |
| `make git-config-command` | Prepare the Git configuration used by build containers; invoked by shared prerequisites. |
| `make gocache` | Create the host Go module and build-cache directories. |
| `make go-list` | Validate the module graph when `GO_LIST_ENABLED=1`; otherwise skip. |
| `make purify-go` | Run formatting, vet and module tidy; can modify source and module files. |
| `make generate-mocks`, `make generate-mocks-client`, `make generate-mocks-local` | Generate mocks when their configuration exists. This module has no mock configuration or client module. |
| `make validate-mockery` | Regenerate configured mocks and verify that generation does not change repository state. |
| `make validate-imports` | Check client replacement and development-version rules. |
| `make validate-package-imports`, `make validate-package-replaces`, `make validate-package-dev-versions` | Check shared package import paths, local replacements and development-version dependencies. |

### Generic testing and tool helpers

| Target | Description |
| --- | --- |
| `make build-integration-tests-generic` | Compile a configured integration-test package; this module has no such package. |
| `make test-ginkgo`, `make test-ginkgo-local`, `make test-ginkgo-privileged` | Run Ginkgo suites locally or in the privileged test container. Wrapper tests use the standard Go test runner instead. |
| `make test-go-acc`, `make test-go-acc-local` | Run the shared coverage helper; `test-go-acc` is skipped on Linux. |
| `make envtest-go`, `make envtest-docker-go`, `make test-env-local` | Run Kubernetes/envtest helpers for controller suites. This module has no controller suite; `test-env-local` deletes and recreates its Kind cluster. |
| `make kind`, `make envtest`, `make helm` | Install the shared Kind, envtest and Helm helper binaries. |

### Generic OpenAPI and JavaScript helpers

| Target | Description |
| --- | --- |
| `make openapi-build`, `make openapi-bundle` | Aggregate OpenAPI bundling, documentation, copying and, for `openapi-build`, code generation. |
| `make openapi-bundle-generic`, `make openapi-bundle-json-generic`, `make openapi-html-doc-generic`, `make openapi-copy-central-spec` | Bundle service YAML/JSON specifications, render API HTML and copy the central specification. |
| `make openapi-lint-generic`, `make validate-openapi-public-spec` | Lint service or public API specifications. |
| `make openapi-generate-code`, `make openapi-generate-code-server-go`, `make openapi-code-server-go-compose`, `make openapi-code-server-go-format` | Generate and format Go server code. |
| `make openapi-generate-code-client-go`, `make openapi-generate-code-client-go-raw`, `make openapi-code-client-go-format`, `make openapi-fix-client-go` | Generate, format and adjust a Go API client. |
| `make openapi-generate-code-client-js` | Generate a TypeScript API client. |
| `make openapi-check-yaml-uptodate-generic`, `make openapi-check-service-field`, `make openapi-validate-auth-exists`, `make openapi-validate-public-service-routes-published` | Validate bundled specifications, service/team metadata, authorization and publication of public routes. |
| `make openapi-check-server-code-uptodate-go`, `make openapi-check-client-code-uptodate-go`, `make openapi-check-client-code-uptodate-js` | Regenerate API code and compare it with the checked-in output. |
| `make openapi-validate`, `make openapi-validate-yaml`, `make openapi-validate-code` | Aggregate specification and generated-code checks. |
| `make openapi-generate-public-spec`, `make openapi-generate-system-scoped-spec` | Merge public or system-scoped specifications. |
| `make openapi-cleanup-spec`, `make openapi-publish-spec` | Clean authorization extensions and copy the selected specification to its destination. |
| `make openapi-build-public-spec`, `make openapi-build-system-scoped-spec` | Generate, clean and publish public or system-scoped specifications. |
| `make build-js`, `make test-js`, `make lint-js` | Run the corresponding npm scripts in the shared Node container. |

### Generic library versioning helpers

| Target | Description |
| --- | --- |
| `make client-bump-version`, `make client-bump-version-dev` | Version a service client module; this artifact has no `pkg/client` module. |
| `make package-bump-version`, `make package-bump-version-dev`, `make check-breaking-changes` | Version or check supported common/application library modules; this artifact is not one of those libraries. |
| `make _require-client`, `make _require-package` | Internal guards restricting versioning operations to the expected module type. |
| `make _validate-main-sync`, `make _check-can-tag` | Internal guards requiring a current `main` branch before production tagging. |

The shared files also declare these phony names without recipes or
prerequisites of their own:

| Target | Description |
| --- | --- |
| `make docker-build`, `make push`, `make openapi-lint`, `make openapi-check-code-uptodate-generic`, `make openapi-validate-code-uptodate`, `make openapi-validate-yaml-uptodate` | Empty phony declarations, not operational aliases. Use the corresponding implemented targets listed above. |
