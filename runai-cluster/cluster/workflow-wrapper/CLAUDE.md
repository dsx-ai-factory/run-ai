# Workflow wrapper

Read the root AGENTS.md and this service's README.md. This is a standalone,
standard-library-only Go module and a container artifact.

`local-dev.sh` does not include this service in `RC_GO_SERVICES`. The README
documents a manual local build using `runai-local/workflow-wrapper:0.0.0-dev`;
that build does not deploy the image or enable injection.

- The wrapper installs itself, runs the task's command as a child process in a
  process group of its own, forwards signals to it, and maps its exit code to
  an action with result files. Add the synchronization barrier or S3 handling
  only when explicitly requested.
- Build both Linux architectures through the shared Makefile targets; the
  Dockerfile packages the cached binaries using TARGETARCH.
- Keep registry credentials and environment-specific publishing destinations
  in the existing private CI configuration.
- Run `make build test lint validate` before opening a PR.
