# Workflow wrapper

An experimental static Go executable for workflow task pods. It prints a hello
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
