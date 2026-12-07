# Workflow wrapper

Read the root AGENTS.md and this service's README.md. This is a standalone,
standard-library-only Go module and an experimental container artifact.

- Keep the wrapper as hello-world plus installation and command handoff until
  real execution behavior is explicitly requested.
- Build both Linux architectures through the shared Makefile targets; the
  Dockerfile packages the cached binaries using TARGETARCH.
- Keep registry credentials and environment-specific publishing destinations
  in the existing private CI configuration.
- Run `make build test lint validate` before opening a PR.
