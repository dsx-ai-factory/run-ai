# AGENTS.md

This repository is the NVIDIA Run:ai monorepo: product source code and
documentation together. This file covers contribution guidance for the whole
monorepo, including secrets handling, local verification, and coding
conventions, plus documentation-specific guidance for the `docs/` tree. For
documentation-only guidance in more depth, see [Documentation Agent
Guide](docs/AGENTS.md).

For contribution mechanics (cloning, the pull request workflow, DCO sign-off,
branching, and code review), see [Contributing](CONTRIBUTING.md). For coding
conventions specific to a single service, see [`CLAUDE.md`](CLAUDE.md) at the
repository root and that service's own `CLAUDE.md`.

## Secrets and Credentials

Never commit secrets, API keys, tokens, or credentials, real or
placeholder-looking-real, to this repository, including in `docs/` examples.
When a doc needs to show a credential-shaped value (a token, a password, a
connection string), use an obviously-fake placeholder (e.g. `<your-api-key>`
or `sk-...redacted...`), not a plausible-looking fabricated one. If you
discover a secret already committed, do not open a public PR referencing it:
report it per [Security](SECURITY.md) instead, since removing it from a
file doesn't remove it from git history.

## Verify Before Opening a PR

There is no single repo-wide gate command: the root `Makefile`'s `build`,
`test`, and `lint` targets only echo `NA` (its `validate` target is real), and
the full pipeline runs remotely, reporting back on the PR as the
`Validate Successful Run` check.

Start with the service you changed. This is what CI runs for you: the
`targets` job in `.github/workflows/pr-fast.yaml` discovers the services a PR
touches and runs all four targets in each, using that service's own Makefile:

```bash
cd <service-dir>            # e.g. runai-cluster/cluster/anyworkload-controller
make build test lint validate
```

Then run whichever language-level checks apply, matching the jobs in
`.github/workflows/pr-checks.yaml` at the versions CI pins:

```bash
# Go
make lint                    # in the service dir; matches the targets job
govulncheck ./...            # matches the govulncheck job
gofmt -l .                   # formatting is not optional in this repo

# Python
ruff check <changed-files>   # CI pins ruff 0.15.15

# JS/TS: from the package directory
npx eslint <changed-files>

# Helm chart changes
helm dependency update control-plane/control-plane-chart
helm lint control-plane/control-plane-chart
helm template control-plane/control-plane-chart > /dev/null

# GitHub Actions workflow changes
actionlint

# Docs (docs/ or fern/) — `fern docs dev` only starts a preview server
# and validates nothing; `fern check` is the actual CI check. Superseded
# versions are generated from release branches first (fern/VERSIONING.md).
tools/materialize-fern-versions.sh --fetch
fern check
python3 ./tools/check-fern-nav.py fern

# CODEOWNERS changes — real target, but no CI job runs it; local check only
make validate                # from the repository root
```

Every commit must be signed off (`git commit -s`): the DCO check gates fork
PRs. See [Contributing](CONTRIBUTING.md).

## Coding Conventions

These apply monorepo-wide; a service's own `CLAUDE.md` wins where it differs.

- **Match the surrounding code.** Mirror the file's existing naming, comment
  density, error-handling style, and test idiom rather than importing
  conventions from elsewhere.
- **Go.** Standard `gofmt` formatting, no exceptions. Wrap errors with
  `fmt.Errorf("...: %w", err)`; never discard an error silently. Controller
  and webhook tests in this repo use Ginkgo/Gomega; follow the existing suite
  structure in the package you are editing.
- **Every source file carries the SPDX header** used across the repo:
  `SPDX-FileCopyrightText` and `SPDX-License-Identifier: Apache-2.0`.
- **Comments explain why, not what.** Do not add comments that restate the
  code, and do not leave commented-out code behind.
- **No new dependencies without a reason.** Prefer the standard library or an
  already-vendored package; a new module in `go.mod` needs justification in the
  PR description.

### Preferred and Deprecated Patterns

```go
// Preferred: error is wrapped with context the caller can act on.
if err := r.Get(ctx, key, &workload); err != nil {
    return fmt.Errorf("get workload %s: %w", key, err)
}

// Deprecated: the original error is destroyed, so callers cannot use
// errors.Is/As and the log loses the cause.
if err := r.Get(ctx, key, &workload); err != nil {
    return errors.New("failed to get workload")
}
```

```go
// Preferred: table-driven test, each case named and independently reported.
for _, tc := range []struct {
    name string
    in   string
    want bool
}{
    {name: "empty input", in: "", want: false},
    {name: "valid name", in: "runai-workload", want: true},
} {
    t.Run(tc.name, func(t *testing.T) { ... })
}

// Deprecated: a single test with several unnamed assertions. The first
// failure hides the rest and the output does not say which case broke.
func TestValidate(t *testing.T) {
    assert(validate(""))
    assert(validate("runai-workload"))
}
```

### IPv6 Support

Run:ai runs on IPv4-only and IPv6-only clusters with the same code and charts. Flag code that breaks either one:

- Build `host:port` with `net.JoinHostPort` and split it with `net.SplitHostPort`. Never `fmt.Sprintf("%s:%d", ...)`, string concatenation or `strings.Split(addr, ":")`.
- `net.JoinHostPort` adds brackets to an IPv6 host. Strip the brackets first from a host that may already have them (user input, config values, annotations), or it ends up as `[[::1]]`.
- Read a URL's host with `u.Hostname()`, not `u.Host`.
- Validate an IP with `net.ParseIP` or `netip.ParseAddr`. Never a regex or a check on the first character.
- Listen on `:port`. Never `0.0.0.0:port` or `tcp4` alone. In `nginx.conf` and chart templates, every IPv4 listener needs its IPv6 counterpart.
- An explicit `[::]` or `::` listener must be skipped when the kernel has no IPv6 (`/proc/net/if_inet6` is missing).
- In chart templates, a host value that can be an IP address (customer-set hosts) needs brackets for IPv6 when joined with a port. Service and DNS names are fine.
- Regexes and PromQL that read `instance` or `host:port` values must accept `[addr]:port`.
- Use hostnames or Service names, not IP addresses.
- Code that builds or parses an address needs a test with an IPv4 and an IPv6 case.

## Engineering Skills

Shared engineering skills live in `.agents/skills/`. The `cel-validation-advisor`
skill has a corresponding symlink under `.claude/skills/`; older skills remain
directly in `.claude/skills/`. The shared skill documents its agent setup.

## Documentation

The rest of this section covers the `docs/` tree specifically: user-facing
product documentation, published via Fern.

Do not proactively edit anything under `docs/` (the user-facing product
documentation) as a side effect of a code change, even if the change affects
a user-visible surface. Only update `docs/` when explicitly asked to in the
task.

**Never edit these, even if explicitly asked:**
[`docs/reference/cli/runai/`](docs/reference/cli/runai/) (the generated CLI
command pages) and [`control-plane/infra/openapi/build/_build/`](control-plane/infra/openapi/build/_build/) (the OpenAPI specs
that Fern reads). Both are
generated output overwritten on the next pipeline run — the CLI pages from
`control-plane/runai-cli/docs`, the specs from the swagger build under
`control-plane/<service>/swagger/source`. A hand edit here is silently lost
and hides real drift from the source owner. If a change is needed, make it at
the source.

When explicitly asked to update `docs/`:

1. Read [Documentation Agent Guide](docs/AGENTS.md) before editing.
2. Locate and update the affected pages under `docs/`, and run `fern docs dev`
   to validate the result.

### Products in Scope

| Product | Slug |
|---|---|
| Self-hosted | `self-hosted` |
| Multi-tenant | `multi-tenant` |

### Repository Layout

| Path | Purpose |
|---|---|
| `docs/` | Markdown source pages |
| `fern/` | Fern navigation config (`docs.yml`, product files, components) |
| `fern/apis/` | Fern API config (`generators.yml`); points at the built OpenAPI specs in `control-plane/infra/openapi/build/_build/` |
| `docs/.agents/skills/` | Repository-local documentation skills |

### Sources of Truth

- **Product behavior, CLI flags, API fields, and defaults**: Run:ai engineering
  source code. Verify all technical claims against source before documenting.
  Do not invent values.
- **Navigation structure**: [`fern/docs.yml`](fern/docs.yml) and [`fern/products/`](fern/products/).
- **Writing standards and repo style**: [Documentation Agent Guide](docs/AGENTS.md).
- **Terminology**: [NVIDIA Run:ai Controlled Word List](docs/terminology.md).
- **Auto-generated content**: CLI reference ([`docs/reference/cli/runai/`](docs/reference/cli/runai/)) and
  REST API specs ([`control-plane/infra/openapi/build/_build/`](control-plane/infra/openapi/build/_build/)) are generated by CI pipelines from source
  elsewhere in this repo. Do not hand-edit the generated output — see the
  never-edit rule above.

### Validated Commands

Preview the documentation site locally:

```bash
fern docs dev
```

### Document Only What Has Shipped

Document behavior only when you can point to it as finished and shipped in
the current source code or a released artifact. An accepted GitHub issue or
merged design decision describes intent, not shipped state: use it to
identify what to verify against the source, not as evidence on its own that
behavior is final. Do not document behavior that is planned, in progress, or
hidden behind a disabled-by-default flag. If a code path looks unfinished or
you cannot tell whether a behavior is final, flag it in the PR description
rather than documenting it as current product behavior.

Documentation changes go through the same review as any other change in this
repository; see [Code Review](CONTRIBUTING.md#code-review).

## Cursor Cloud specific instructions

Cloud Agents bootstrap with `scripts/cloud-agent-install.sh` (install) and
`scripts/cloud-agent-start.sh` (starts Docker and resumes an existing Kind
cluster). The full local platform is built and deployed with
[`local-dev.sh`](local-dev.md); allow 30+ minutes on first run.

- **Container runtime:** Docker runs inside the agent VM (`fuse-overlayfs`
  storage driver). Use `sg docker -c '…'` in a fresh shell if
  `docker: permission denied` appears before re-login.
- **Builder image pulls:** Export `DOCKERHUB_PROXY=mirror.gcr.io/` when Docker
  Hub pulls fail; `local-dev.sh` forwards this to service `make` targets.
- **Per-service checks:** `cd <service-dir> && make test` (see [Verify Before
  Opening a PR](#verify-before-opening-a-pr)).
- **Private Go modules:** Set `GITHUB_TOKEN` when `github.com/run-ai/*` modules
  are not reachable without auth.
- **Local UI:** After `./local-dev.sh`, open `https://runai.local` (credentials
  are printed in the script summary). Ensure `127.0.0.1 runai.local` is in
  `/etc/hosts` (the start script adds it).
