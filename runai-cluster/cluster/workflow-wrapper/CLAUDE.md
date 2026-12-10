# Workflow wrapper

Read the root AGENTS.md and this service's README.md. This is a standalone,
standard-library-only Go module and a container artifact.

`local-dev.sh` does not include this service in `RC_GO_SERVICES`. The README
documents a manual local build using `runai-local/workflow-wrapper:0.0.0-dev`;
that build does not deploy the image or enable injection.

- Keep the wrapper as hello-world plus installation until real execution
  behavior is explicitly requested. Do not execute supplied application commands.
- Build both Linux architectures through the shared Makefile targets; the
  Dockerfile packages the cached binaries using TARGETARCH.
- Keep registry credentials and environment-specific publishing destinations
  in the existing private CI configuration.
- Run `make build test lint validate` before opening a PR.
