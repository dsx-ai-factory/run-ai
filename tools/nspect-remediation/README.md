# Go dependency remediation

Prepares dependency-only pull requests for supported Go vulnerability findings.
It discovers affected modules, applies version updates, tidies and builds them,
and reports successful, skipped, and failed changes for review.

## Formal issue links

Complete fixes link to their original finding. The agent creates the formal
GitHub Development-panel relationship and reads it back to verify that exactly
one intended issue is linked. A comment or mention alone does not satisfy this
check. Existing PRs are checked too, so a missing link can be repaired without
rebuilding the dependency changes.

Link failures fail the agent run and preserve the PR URL in its report.
Maintainer approval is reported separately. The agent does not grant approval,
approve PRs, or merge them. After linking or a later approval change, a small
verification marker refreshes the existing issue-reference check.

## Partial fixes

A partial fix creates a scoped tracking issue covering the successful module
updates. The PR links only to that scoped issue. Its report describes completed
work, remaining work, and the relationship to the original finding.

Merging the partial PR closes the scoped issue while leaving the original
finding open. The scoped issue needs its own maintainer approval; approval and
finding labels are not copied from the original issue.

Reruns reuse the same scoped issue, including recovery after issue creation
succeeded but its response was lost. Human notes outside the managed report
are preserved. Closed scoped issues are not automatically reopened or replaced.
If an approved scope expands, a maintainer must remove approval before the
agent updates it.

Once a PR has a scoped issue, later complete reruns continue using that issue.
If a formerly complete fix becomes partial, the agent moves the original manual
closing link to the scoped issue and verifies that the original is no longer
a closing reference. Unexpected links or closing keywords that cannot be
removed safely require human review.

## Dependency checks

All tracked Go modules are considered, including nested third-party and
integration-test modules. Vendor directories and service templates are skipped.
Local replacement dependencies are processed before their consumers.

Each changed module runs tidy, resolved-version verification, and build. Failed
updates are rolled back; dependent changes are blocked. Tidy and build failures
are compared with an unchanged base when possible. Unrelated requirement
changes, large transitive upgrades, and directive changes are flagged for review.
Only dependency manifest changes can be published.

PR updates preserve human notes, use a branch lease, and stop when human commits
would be overwritten. Closed or merged PRs are not duplicated. The next container
scan must still verify the shipped image.

## Verification

The implementation uses the Python standard library, Go, and Git. Run the
regression suite from the repository root:

```sh
python3 -m unittest discover -s tools/nspect-remediation -v
```

The suite exercises real Go module updates and builds, rollback, Git publishing
to a temporary repository, and simulated issue/PR API interactions. It covers
formal link verification, issue reuse, approval boundaries, and recovery from
interrupted publication.
