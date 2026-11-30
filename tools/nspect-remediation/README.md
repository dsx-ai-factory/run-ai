# nSpect Go dependency remediation

The `nSpect Go remediation` workflow prepares one dependency-only PR per nSpect
Action Item ID. It runs on a GitHub Actions runner; it needs no resident service
or model subscription. Issue content is parsed as data, never executed as shell
commands or agent instructions.

## Operation

- Every 30 minutes, scan open container CVE action items in the tracker. This also
  catches issues updated by scanner workflows using `GITHUB_TOKEN`.
- Handle `opened`, `edited`, `labeled`, and `reopened` issue events immediately for
  findings in the code repository.
- Accept `repository_dispatch` with event type `nspect-go-remediation` and a
  `client_payload` containing `repository` and `issue_number`. Only the configured
  tracker and the code repository are accepted. The scanner can use this for
  immediate cross-repository execution; polling requires no tracker changes.
- Provide a manual `workflow_dispatch`: supply a tracker issue number or leave it
  empty to scan all open findings. Manual runs default to plan only. Enable
  `publish` to apply changes and open/update PRs. Manual publishing retries even
  unchanged inputs, allowing transient failures in partial fixes to be retried.

Schedules and dispatches become available after the workflow is merged into the
default branch. Automatic events publish changes; merging PRs remains a human
decision. No auto-approval or auto-merge is configured.

## Credentials and configuration

Configure `NSPECT_PUBLISH_TOKEN` before enabling unattended publishing:

- `NSPECT_PUBLISH_TOKEN`: Contents and Pull requests write access to the code
  repository, and Issues read/write access to the private tracker. Use an
  organization-authorized service credential scoped to these repositories.
- Optional `NSPECT_TRACKER_TOKEN`: separate tracker Issues read/write credential.
  When absent, tracker access uses `NSPECT_PUBLISH_TOKEN`, then the existing
  read-only `GH_TOKEN` for plan-only runs. A separate tracker credential must also
  be able to read the code repository's PRs to create and verify formal links.
- `NSPECT_GO_READ_TOKEN`: read-only access to private Go dependency repositories,
  needed only for modules with private dependencies. Without it those modules
  may fail validation and are reported for human follow-up; public modules can
  still be remediated.

The live example confirmed that `GIT_HUB_OSS` cannot push here,
`DEVOPS_RUNAI_AUTOTAG_TOKEN` can push but cannot create PRs, and the existing
`GH_TOKEN` can read the tracker but cannot comment. They are not silently reused
as publishing credentials. Publish runs fail before module validation when
`NSPECT_PUBLISH_TOKEN` is missing. Plan-only runs still work with `GH_TOKEN`.

Organization SSO must authorize the credentials for their repositories. Go
processes receive dependency-fetch credentials but not the tracker or PR API
tokens. Command diagnostics redact token values.

Repository issue-approval and linkage checks still apply to service-account PRs.
For complete fixes, the agent creates the formal Development-panel link using
GitHub's `addCloseIssueReferences` GraphQL mutation, then reads the PR's
`closingIssuesReferences` back to verify that exactly the intended issue is
linked. Comments and mentions are not treated as formal links. The same check
runs for cached PRs, repairing missing links without rebuilding. Link failures
fail the workflow and preserve the created PR URL in the result report.

Private issue identifiers stay out of the public PR body. A nonsensitive
verification marker refreshes the PR body after linking, triggering the existing
issue-reference check again. Existing links to other issues require human review;
the agent does not silently remove them or link a second issue. Missing
`issue/approved` is reported separately and must be resolved by a maintainer.
When a later run observes approval being added or removed, it refreshes the
validation marker again so the existing CI gate checks the new approval state.
This tool does not approve issues, approve or merge PRs, or change review policy.

The optional repository variable `NSPECT_TRACKER_REPOSITORY` overrides the default
tracker name, which is the code repository's full name followed by `-internal`.
No second workflow needs to be installed in the tracker.

## Remediation rules

The parser accepts the nSpect-managed section and its JSON metadata, Go package
rows, and an unambiguous fixed version. Multiple rows for the same module are
deduplicated. Multiple packages can share a fixed version. Ambiguous lists of
different fixes, missing fixes, non-Go packages, major module-path migrations,
and local/fork replacements of the vulnerable package need human review.

Discovery uses all tracked `go.mod` files, including nested third-party and
integration-test modules. Vendor directories and service templates are skipped.
Already fixed requirements are skipped. Active same-path version replacements
are checked and upgraded too, without downgrading the requirement.

Updates run in a disposable clone. Local replacement dependencies are processed
before their consumers. Each updated module runs:

```sh
GOTOOLCHAIN=auto GOWORK=off go mod tidy
GOTOOLCHAIN=auto GOWORK=off go list -m -json all
GOTOOLCHAIN=auto GOWORK=off go build ./...
```

The resolved graph must no longer select the target below the scanner's fixed
version. Failed updates are rolled back, and dependent updates are blocked. A
tidy/build failure is retried on a separate unchanged base clone to distinguish
existing failures from regressions. Other requirements, major/minor transitive
changes, large dependency updates, and Go/toolchain/replace changes are flagged.
The existing PR pipeline performs service tests, lint, build, and validation.
Validation has a 90-minute total budget and a 10-minute per-command timeout by
default. Remaining modules are reported when the budget expires, so successful
changes can still become a partial PR before the Actions job deadline. Override
these limits with `--budget-seconds` and `--timeout`.

Only `go.mod` and `go.sum` changes can be published. The branch is
`nspect/<hash-of-action-item-id>`. A finding fingerprint and base commit avoid
repeating completed work. Concurrency is serialized per action item; branch
updates use a lease. Human commits stop branch replacement, and human notes
outside the generated PR section are preserved. A push that succeeded before PR
creation failed can be resumed. Closed or merged PRs are never duplicated.

Successful modules are published even if others fail, with `[partial]` in the
title. If none succeed, only the tracker comment is updated. Partial PRs never
close the original finding automatically: formal linking is blocked for human
review because GitHub's formal closing link would close an unresolved finding
when the PR merges. For complete fixes, the formal link closes the linked issue
on merge. The next nSpect container scan must still verify the shipped image.

## Local use and examples

Requires Python 3.10+, Go, Git, and `gh` for authenticated Git transport. The
Python implementation has no third-party runtime dependencies. Go automatically
downloads the toolchain required by each module.

Read an API-format issue snapshot and produce a plan:

```sh
python3 tools/nspect-remediation/remediate.py \
  --issue-file /tmp/nspect-issue.json --output /tmp/nspect-plan.json
```

Run tidy/build without publishing:

```sh
python3 tools/nspect-remediation/remediate.py \
  --issue-file /tmp/nspect-issue.json --apply --output /tmp/nspect-result.json
```

For live operation, set `NSPECT_TRACKER_TOKEN` and `NSPECT_PUBLISH_TOKEN` in the
environment, then pass `--issue <number> --apply --publish`. Set `GH_TOKEN` for
`gh`'s Git credential helper as well. `--tracker <owner/repository>` and
`--repository <owner/repository>` override repository selection. An offline
snapshot can be published with `--skip-tracker-comment` when tracker writes are
handled separately. Output JSON includes detailed validation diagnostics and
should be kept private. Pass `--retry` to retry an existing PR even when the
finding inputs and base commit have not changed.

Run the reproducible end-to-end example and regression suite:

```sh
python3 -m unittest discover -s tools/nspect-remediation -v
```

The integration example creates a local Go module proxy with vulnerable and fixed
versions, nested modules, an already fixed module, a breaking update, and a
preexisting build failure. It uses real `go mod tidy`, graph verification,
`go build`, signed-off Git commits, and pushes to a temporary bare repository.
A simulated GitHub API verifies that two full runs update one PR and one status
comment, preserve human notes, and omit private tracker details from the PR.
The test workflow runs this example on implementation PRs without credentials.

For an opt-in live example before merging the implementation, put
`Example finding: GHSA-...` (with a real advisory ID) on its own line in the
implementation PR body and apply the `nspect-example` label. The test workflow
then uses the PR's tool against a separate checkout of the default branch and
publishes the real remediation result using repository credentials. This is
restricted to same-repository PRs; fork code never receives the credentials.
It forces one complete publication attempt, then repeats the same input to check
that the existing PR is reused. The dedicated publisher secret must be configured.
Removing the label prevents subsequent pushes from repeating the example.
