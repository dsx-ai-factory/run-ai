# Workflow wrapper

Read the root AGENTS.md and this service's README.md. This is a standalone Go
module and a container artifact.

`local-dev.sh` does not include this service in `RC_GO_SERVICES`. The README
documents a manual local build using `runai-local/workflow-wrapper:0.0.0-dev`;
that build does not deploy the image or enable injection.

- The wrapper installs itself, runs the task's command as a child process in a
  process group of its own, forwards signals to it, and maps its exit code to
  an action with exit markers. Add S3 handling only when explicitly requested.
- With `--input`, the installer, which then runs as root, creates each input's
  folder and makes the inputs readable by all users. It walks each input
  through `os.Root` and skips symbolic links, so that it changes nothing
  outside of the inputs; keep it that way.
- With `--group-port`, the wrappers of a group's tasks reach each other over
  TCP (`cmd/group.go`): the synchronized start's barrier (`HELLO`) and the
  group stop (`STOP`). Cluster-sync and the external workload integrator parse
  the `exit-code` record `<code>:<action>[:<tasks>[:<cause>]]`; change them
  together with its format.
- Use `datastructs.Set` for sets. Build and split addresses with
  `net.JoinHostPort`, and test the group with both IPv4 and IPv6 loopback
  addresses.
- Build both Linux architectures through the shared Makefile targets; the
  Dockerfile packages the cached binaries using TARGETARCH.
- Keep registry credentials and environment-specific publishing destinations
  in the existing private CI configuration.
- Run `make build test lint validate` before opening a PR.
