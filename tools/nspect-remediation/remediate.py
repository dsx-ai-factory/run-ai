# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

"""Prepare one dependency-only remediation PR per nSpect action item."""

import argparse
from dataclasses import asdict, dataclass, field
from functools import total_ordering
import hashlib
import json
import os
from pathlib import Path
import re
import signal
import subprocess
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request


LABELS = {"nspect-action-item", "nspect-type-container_cve"}
PACKAGE = re.compile(r"[A-Za-z0-9][A-Za-z0-9._~/-]*\Z")
VERSION = re.compile(
    r"v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)"
    r"(?:-([0-9A-Za-z.-]+))?(?:\+([0-9A-Za-z.-]+))?\Z"
)
MARKER = "<!-- nspect-remediation:"


class NeedsHuman(ValueError):
    pass


@total_ordering
class GoVersion:
    def __init__(self, value):
        if not isinstance(value, str) or len(value) > 128:
            raise NeedsHuman("Invalid or oversized Go version")
        match = VERSION.fullmatch(value)
        if not match:
            raise NeedsHuman(f"Unsupported Go version: {value!r}")
        self.release = tuple(int(match[i]) for i in (1, 2, 3))
        self.pre = match[4]
        if self.pre and any(
            not part or (part.isdigit() and len(part) > 1 and part.startswith("0"))
            for part in self.pre.split(".")
        ):
            raise NeedsHuman(f"Invalid prerelease version: {value!r}")
        self.value = "v" + value.removeprefix("v")

    def __eq__(self, other):
        return (self.release, self.pre) == (other.release, other.pre)

    def __lt__(self, other):
        if self.release != other.release:
            return self.release < other.release
        if self.pre == other.pre:
            return False
        if not self.pre or not other.pre:
            return bool(self.pre)
        left, right = self.pre.split("."), other.pre.split(".")
        for a, b in zip(left, right):
            if a == b:
                continue
            if a.isdigit() and b.isdigit():
                return int(a) < int(b)
            if a.isdigit() != b.isdigit():
                return a.isdigit()
            return a < b
        return len(left) < len(right)


def section(body, heading):
    match = re.search(rf"^## {re.escape(heading)}\s*\n(.*?)(?=^## |\Z)", body, re.M | re.S)
    return match[1] if match else ""


def bullet(body, name):
    match = re.search(rf"^- \*\*{re.escape(name)}:\*\*\s*(.+)$", body, re.M)
    return match[1].strip() if match else ""


@dataclass
class Finding:
    action_id: str
    finding_id: str
    severity: str
    fixes: dict
    teams: list
    components: list

    @property
    def key(self):
        return hashlib.sha256(self.action_id.encode()).hexdigest()[:24]

    @property
    def fingerprint(self):
        return hashlib.sha256(json.dumps(asdict(self), sort_keys=True).encode()).hexdigest()


def parse_issue(issue):
    labels = {item["name"] if isinstance(item, dict) else item for item in issue.get("labels", [])}
    if not LABELS <= labels:
        raise NeedsHuman("Only nSpect container CVE action items are supported")
    body = issue.get("body") or ""
    if len(body) > 250_000:
        raise NeedsHuman("Issue body exceeds the parser limit")
    managed = re.findall(r"<!-- nspect-managed:start -->(.*?)<!-- nspect-managed:end -->", body, re.S)
    if len(managed) != 1:
        raise NeedsHuman("Expected exactly one nSpect-managed section")
    body = managed[0]
    metadata = re.findall(r"<!-- nspect-action-item:\s*(\{.*?\})\s*-->", body, re.S)
    if len(metadata) != 1:
        raise NeedsHuman("Missing or ambiguous nSpect metadata")
    try:
        meta = json.loads(metadata[0])
    except json.JSONDecodeError as exc:
        raise NeedsHuman("Invalid nSpect metadata JSON") from exc
    action_id = meta.get("action_item_id", "")
    if not isinstance(action_id, str) or not re.fullmatch(r"[A-Za-z0-9_-]{8,128}", action_id):
        raise NeedsHuman("Missing or invalid Action Item ID")
    if meta.get("finding_type") != "container_cve":
        raise NeedsHuman("Finding is not a container CVE")
    severity = meta.get("severity", "UNKNOWN")
    if not isinstance(severity, str) or severity not in {"LOW", "MEDIUM", "HIGH", "CRITICAL", "UNKNOWN"}:
        raise NeedsHuman("Missing or invalid finding severity")
    if bullet(body, "Fix Available").lower() != "yes":
        raise NeedsHuman("No fix is available")
    finding_id = bullet(body, "Finding ID")
    if not re.fullmatch(r"(?:GHSA-[a-z0-9]{4}-[a-z0-9]{4}-[a-z0-9]{4}|CVE-\d{4}-\d{4,})", finding_id):
        raise NeedsHuman("Missing or invalid finding ID")
    packages = set()
    for line in section(body, "Affected Packages").splitlines():
        cells = [cell.strip().strip("`") for cell in line.strip().strip("|").split("|")]
        if len(cells) != 2 or cells[0] == "Package" or re.fullmatch(r"[-: ]+", cells[0]):
            continue
        package, current = cells
        if not PACKAGE.fullmatch(package) or "." not in package.split("/")[0] or ".." in package.split("/"):
            raise NeedsHuman("Affected package is not an unambiguous Go module path")
        GoVersion(current)
        packages.add(package)
    if not packages:
        raise NeedsHuman("No Go module packages found")
    raw_fixed = bullet(body, "Fixed Package Versions").strip("`")
    # A flat list cannot reliably associate multiple packages with multiple fixes.
    # Refuse it instead of guessing from prose or executing issue instructions.
    versions = [GoVersion(v.strip().strip("`")).value for v in raw_fixed.split(",")]
    if len(versions) != 1:
        raise NeedsHuman("Multiple fixed versions need an explicit package-to-version mapping")
    fixed = versions[0]
    for package in packages:
        major = re.search(r"/v([1-9][0-9]*)$", package)
        expected = int(major[1]) if major else None
        if expected and GoVersion(fixed).release[0] != expected:
            raise NeedsHuman("Fix requires a module major-version migration")
    teams = sorted(set(re.findall(r"@([A-Za-z0-9-]+/[A-Za-z0-9_-]+)", section(body, "Component Ownership"))))
    components = sorted(filter(None, (c.strip() for c in bullet(body, "Affected Components").split(","))))
    return Finding(action_id, finding_id, severity,
                   {p: fixed for p in sorted(packages)}, teams, components)


def command(args, cwd, timeout=300, go=False, split_stderr=False):
    env = os.environ.copy()
    if go:
        # Build processes do not need GitHub write credentials.
        for key in list(env):
            if key.endswith("TOKEN") or key in {"GH_TOKEN", "GITHUB_TOKEN"}:
                env.pop(key)
        env.update(GOTOOLCHAIN="auto", GOWORK="off", GOFLAGS="-p=2", GOMAXPROCS="2")
        credential = env.pop("NSPECT_GO_CREDENTIAL", "")
        if credential:
            env.update(GIT_CONFIG_COUNT="2",
                       GIT_CONFIG_KEY_0=f"url.https://x-access-token:{credential}@github.com/.insteadOf",
                       GIT_CONFIG_VALUE_0="https://github.com/",
                       GIT_CONFIG_KEY_1=f"url.https://x-access-token:{credential}@github.com/.insteadOf",
                       GIT_CONFIG_VALUE_1="git@github.com:")
    with subprocess.Popen(args, cwd=cwd, env=env, text=True, start_new_session=True,
                          stdout=subprocess.PIPE,
                          stderr=subprocess.PIPE if split_stderr else subprocess.STDOUT) as process:
        try:
            output, diagnostics = process.communicate(timeout=timeout)
        except subprocess.TimeoutExpired:
            # Go spawns compilers and Git processes. End the complete command,
            # so a timeout cannot leave children using a deleted checkout.
            try:
                os.killpg(process.pid, signal.SIGKILL)
            except ProcessLookupError:
                pass
            process.communicate()
            return 124, f"Command timed out after {timeout}s"
        if process.returncode and diagnostics:
            output += diagnostics
        for name, value in os.environ.items():
            if ("TOKEN" in name or "CREDENTIAL" in name) and len(value) >= 8:
                output = output.replace(value, "<redacted>")
        return process.returncode, output


def checked(args, cwd, timeout=300, go=False, split_stderr=False):
    code, output = command(args, cwd, timeout, go, split_stderr)
    if code:
        raise RuntimeError(f"{args[0]} {args[1]} failed ({code}): {output[-4000:]}")
    return output


def mod_json(path):
    # Editing is a local operation; avoid downloading a toolchain for discovery.
    env = dict(os.environ, GOTOOLCHAIN="local", GOWORK="off")
    result = subprocess.run(["go", "mod", "edit", "-json", str(path)], env=env,
                            capture_output=True, text=True, timeout=30)
    if result.returncode:
        raise NeedsHuman(f"Cannot parse {path.name}: {result.stderr[-1000:]}")
    return json.loads(result.stdout)


@dataclass
class Module:
    path: str
    updates: dict = field(default_factory=dict)
    dependencies: list = field(default_factory=list)
    status: str = "unaffected"
    reason: str = "Package not required"
    warnings: list = field(default_factory=list)


def discover(root, finding):
    paths = checked(["git", "ls-files", "-z", "**/go.mod", "go.mod"], root).split("\0")
    modules, data = {}, {}
    for name in sorted(filter(None, paths)):
        path = Path(name)
        if "vendor" in path.parts:
            continue
        relative = str(path.parent)
        module = Module(relative)
        modules[relative] = module
        if any("{{" in part or part == "new-service-template" for part in path.parts):
            module.status, module.reason = "skipped", "Service template"
            continue
        if (root / name).is_symlink() or not (root / name).resolve().is_relative_to(root.resolve()):
            module.status, module.reason = "blocked", "Module path escapes checkout"
            continue
        try:
            data[relative] = mod_json(root / name)
        except NeedsHuman as exc:
            module.status, module.reason = "blocked", str(exc)
    for relative, spec in data.items():
        module = modules[relative]
        requires = {r["Path"]: r["Version"] for r in spec.get("Require") or []}
        replacements = spec.get("Replace") or []
        for replacement in replacements:
            new = replacement["New"]
            if not new.get("Version"):
                if replacement["Old"]["Path"] not in requires:
                    continue
                target = (root / relative / new["Path"]).resolve()
                if not target.is_relative_to(root.resolve()):
                    module.status, module.reason = "blocked", "Local replacement escapes checkout"
                    continue
                target_name = str(target.relative_to(root.resolve()))
                if target_name in modules:
                    module.dependencies.append(target_name)
                elif not (target / "go.mod").exists():
                    module.status, module.reason = "blocked", f"Missing local replacement: {new['Path']}"
        for package, fixed in finding.fixes.items():
            current = requires.get(package)
            if not current:
                continue
            applicable = [r for r in replacements if r["Old"]["Path"] == package
                          and (not r["Old"].get("Version") or r["Old"]["Version"] == current)]
            effective = current
            if applicable:
                replacement = applicable[-1]
                new = replacement["New"]
                if new["Path"] != package or not new.get("Version"):
                    module.status, module.reason = "blocked", f"{package} has a fork or local replacement; needs review"
                    continue
                effective = new["Version"]
            try:
                vulnerable = GoVersion(effective) < GoVersion(fixed)
            except NeedsHuman as exc:
                module.status, module.reason = "blocked", str(exc)
                continue
            if vulnerable:
                module.updates[package] = {"from": effective, "to": fixed, "replacement": applicable}
            elif module.status == "unaffected":
                module.status, module.reason = "skipped", f"{package} already at or above {fixed}"
        if module.updates and module.status != "blocked":
            module.status, module.reason = "pending", "Requires dependency update"
    return modules


def ordered_modules(modules):
    ordered, visiting, visited = [], set(), set()

    def visit(name):
        if name in visiting:
            modules[name].status, modules[name].reason = "blocked", "Cycle in local replacement graph"
            return
        if name in visited:
            return
        visiting.add(name)
        for dependency in sorted(modules[name].dependencies):
            visit(dependency)
        visiting.remove(name)
        visited.add(name)
        ordered.append(name)

    for name in sorted(modules):
        visit(name)
    return ordered


def clone(source, target):
    checked(["git", "clone", "--shared", "--quiet", "--no-checkout", str(source), str(target)], source)
    checked(["git", "checkout", "--quiet", "--detach", checked(["git", "rev-parse", "HEAD"], source).strip()], target)


def snapshot(root):
    paths = checked(["git", "ls-files", "--cached", "--others", "--exclude-standard", "-z"], root).split("\0")
    return {p: (root / p).read_bytes() for p in paths
            if p and Path(p).name in {"go.mod", "go.sum"} and (root / p).is_file()}


def restore(root, before):
    current = snapshot(root)
    for path in current.keys() | before.keys():
        if path in before:
            (root / path).write_bytes(before[path])
        elif (root / path).exists():
            (root / path).unlink()
    # Tidy can create previously untracked go.sum files.
    for name in checked(["git", "ls-files", "--others", "--exclude-standard", "-z"], root).split("\0"):
        if name and Path(name).name in {"go.mod", "go.sum"} and name not in before:
            (root / name).unlink()


def dependency_warnings(before, after, targets):
    warnings = []
    old = {r["Path"]: r["Version"] for r in before.get("Require") or []}
    new = {r["Path"]: r["Version"] for r in after.get("Require") or []}
    changed = []
    for package in sorted(old.keys() | new.keys()):
        if old.get(package) == new.get(package) or package in targets:
            continue
        changed.append(f"{package}: {old.get(package, 'added')} -> {new.get(package, 'removed')}")
        if package in old and package in new:
            if GoVersion(new[package]).release[:2] != GoVersion(old[package]).release[:2]:
                warnings.append(f"Transitive major/minor change: {changed[-1]}")
    if changed:
        warnings.append("Other requirement changes: " + "; ".join(changed[:20])
                        + (f"; and {len(changed) - 20} more" if len(changed) > 20 else ""))
    if len(changed) >= 10:
        warnings.append(f"Large transitive update: {len(changed)} other requirements changed")
    for key in ("Go", "Toolchain", "Replace", "Exclude"):
        if before.get(key) != after.get(key):
            warnings.append(f"{key} directive changed; review the manifest diff")
    return warnings


def verify(root, module, finding, timeout):
    cwd = root / module.path
    raw = checked(["go", "list", "-m", "-json", "all"], cwd, timeout, go=True, split_stderr=True)
    decoder, remaining, selected = json.JSONDecoder(), raw.lstrip(), {}
    while remaining:
        item, end = decoder.raw_decode(remaining)
        selected[item["Path"]] = item
        remaining = remaining[end:].lstrip()
    for package, fixed in finding.fixes.items():
        item = selected.get(package)
        if not item:
            continue
        effective = item.get("Replace", item)
        if effective.get("Path") != package or not effective.get("Version"):
            raise NeedsHuman(f"Cannot verify replaced dependency {package}")
        if GoVersion(effective["Version"]) < GoVersion(fixed):
            raise NeedsHuman(f"Resolved {package} remains below {fixed}")


def execute(root, baseline, modules, finding, timeout, budget=5400):
    order = ordered_modules(modules)
    deadline = time.monotonic() + budget

    def remaining_timeout():
        return max(1, min(timeout, int(deadline - time.monotonic())))

    def run_go(args, cwd):
        if time.monotonic() >= deadline:
            raise RuntimeError("Run time budget exhausted; retry the remaining modules")
        return checked(args, cwd, remaining_timeout(), go=True)

    for name in order:
        module = modules[name]
        if module.status != "pending":
            continue
        if time.monotonic() >= deadline:
            module.status, module.reason = "blocked", "Run time budget exhausted; retry remaining modules"
            continue
        print(f"Validating {module.path}", flush=True)
        blocked = [d for d in module.dependencies if modules[d].status in {"failed", "blocked"}]
        if blocked:
            module.status, module.reason = "blocked", "Local dependencies failed: " + ", ".join(blocked)
            continue
        before = snapshot(root)
        spec = mod_json(root / name / "go.mod")
        operation = "update"
        try:
            for package, update in module.updates.items():
                current = next(item["Version"] for item in spec.get("Require") or [] if item["Path"] == package)
                required = max(GoVersion(current), GoVersion(update["to"])).value
                flags = [f"-require={package}@{required}"]
                for replacement in update["replacement"]:
                    old = replacement["Old"]
                    old_key = old["Path"] + ("@" + old["Version"] if old.get("Version") else "")
                    flags += [f"-dropreplace={old_key}", f"-replace={package}={package}@{update['to']}"]
                run_go(["go", "mod", "edit", *flags], root / name)
            operation = "tidy"
            run_go(["go", "mod", "tidy"], root / name)
            operation = "verify"
            verify(root, module, finding, remaining_timeout())
            operation = "build"
            run_go(["go", "build", "./..."], root / name)
            after = mod_json(root / name / "go.mod")
            module.warnings = dependency_warnings(spec, after, finding.fixes)
            module.status, module.reason = "updated", "Tidy, resolved-version verification, and build passed"
        except (RuntimeError, NeedsHuman) as exc:
            restore(root, before)
            module.status = "failed"
            module.reason = f"{operation} failed: {exc}"
            if operation in {"tidy", "build"}:
                if time.monotonic() >= deadline:
                    module.warnings.append("Baseline comparison unavailable: run time budget exhausted")
                    continue
                baseline_before = snapshot(baseline)
                base_code, base_log = command(["go", "mod", "tidy"], baseline / name, remaining_timeout(), go=True)
                baseline_tidy_failed = base_code != 0
                if operation == "build" and not baseline_tidy_failed:
                    if time.monotonic() >= deadline:
                        base_code, base_log = 124, "Run time budget exhausted before baseline build"
                    else:
                        base_code, base_log = command(["go", "build", "./..."], baseline / name, remaining_timeout(), go=True)
                restore(baseline, baseline_before)
                classification = "also fails on unchanged base" if base_code else "passes on unchanged base; introduced by update"
                if operation == "build" and baseline_tidy_failed:
                    classification = "unchanged base cannot tidy; build comparison unavailable"
                if base_code == 124:
                    classification = "unchanged base timed out; comparison inconclusive"
                module.warnings.append(f"Baseline: {classification}")
                if base_code:
                    module.warnings.append("Baseline output: " + base_log[-2000:])


class GitHub:
    def __init__(self, token):
        self.token = token

    def request(self, method, path, data=None):
        headers = {"Accept": "application/vnd.github+json", "X-GitHub-Api-Version": "2022-11-28",
                   "User-Agent": "nspect-go-remediation", "Content-Type": "application/json"}
        if self.token:
            headers["Authorization"] = "Bearer " + self.token
        request = urllib.request.Request("https://api.github.com/" + path, method=method,
                                         data=json.dumps(data).encode() if data is not None else None,
                                         headers=headers)
        for attempt in range(3):
            try:
                with urllib.request.urlopen(request, timeout=60) as response:
                    payload = response.read()
                    return json.loads(payload) if payload else None
            except urllib.error.HTTPError as exc:
                # Only GET is safe to retry: a failed POST response may hide a
                # successful PR or comment creation, which would create duplicates.
                if method == "GET" and exc.code in {429, 502, 503, 504} and attempt < 2:
                    time.sleep(2 ** attempt)
                    continue
                raise RuntimeError(f"GitHub {method} {path.split('?')[0]} returned HTTP {exc.code}") from exc

    def graphql(self, query, variables):
        result = self.request("POST", "graphql", {"query": query, "variables": variables})
        if result.get("errors") or result.get("data") is None:
            # GraphQL error messages can contain private repository/issue names.
            raise RuntimeError("GitHub issue-link API failed; verify schema support and access to both repositories")
        return result["data"]

    def pages(self, path):
        items, page = [], 1
        while True:
            result = self.request("GET", path + ("&" if "?" in path else "?") + f"per_page=100&page={page}")
            items.extend(result)
            if len(result) < 100:
                return items
            page += 1


def report(finding, modules):
    lines = [f"Remediate {finding.finding_id} ({finding.severity})", "",
             "Dependency targets:", *[f"- `{p}` → `{v}`" for p, v in finding.fixes.items()], ""]
    for state in ("updated", "failed", "blocked", "pending", "skipped"):
        entries = [m for m in modules.values() if m.status == state]
        if not entries:
            continue
        lines += [f"### {state.title()} ({len(entries)})", ""]
        for module in entries:
            # Raw compiler output belongs in the local/private report, never a public PR.
            reason = module.reason.splitlines()[0]
            if module.status == "failed":
                reason = "Validation failed; changes rolled back. See the private tracking issue/run."
            lines += [f"- `{module.path}`: {reason}"]
            lines += [f"  - {w}" for w in module.warnings if not w.startswith("Baseline output:")]
        lines.append("")
    lines += ["Human review is required. nSpect verifies remediation in the next container scan."]
    return "\n".join(lines)


def private_details(modules):
    lines = []
    for module in modules.values():
        if module.status != "failed":
            continue
        details = module.reason + "\n" + "\n".join(module.warnings)
        lines += [f"\n<details><summary>{module.path}: validation output</summary>\n",
                  "\n```text\n" + details.replace("```", "'''")[-6000:] + "\n```\n</details>"]
    return "\n".join(lines)


def state_marker(finding, base):
    return f"{MARKER} {json.dumps({'key': finding.key, 'fingerprint': finding.fingerprint, 'base': base}, sort_keys=True)} -->"


def upsert_comment(client, repo, issue_number, body, key):
    comments = client.pages(f"repos/{repo}/issues/{issue_number}/comments")
    matches = [c for c in comments if c.get("body", "").startswith(f"{MARKER} {key} -->")]
    body = f"{MARKER} {key} -->\n\n" + body
    if matches:
        if matches[0]["body"] != body:
            client.request("PATCH", f"repos/{repo}/issues/comments/{matches[0]['id']}", {"body": body})
    else:
        client.request("POST", f"repos/{repo}/issues/{issue_number}/comments", {"body": body})


def closing_issue_ids(client, pr_id):
    ids, cursor = set(), None
    while True:
        result = client.graphql("""
            query RemediationIssueLinks($id: ID!, $cursor: String) {
              node(id: $id) {
                ... on PullRequest {
                  closingIssuesReferences(first: 100, after: $cursor) {
                    nodes { id }
                    pageInfo { hasNextPage endCursor }
                  }
                }
              }
            }
        """, {"id": pr_id, "cursor": cursor})
        node = result.get("node")
        if not node or "closingIssuesReferences" not in node:
            raise RuntimeError("Cannot verify the PR's formal issue links with the tracker credential")
        connection = node["closingIssuesReferences"]
        ids.update(issue["id"] for issue in connection["nodes"])
        if not connection["pageInfo"]["hasNextPage"]:
            return ids
        cursor = connection["pageInfo"]["endCursor"]


def ensure_issue_link(client, repository, pr, source_repo, source_number):
    issue = client.request("GET", f"repos/{source_repo}/issues/{source_number}")
    if issue.get("state") != "open" or "pull_request" in issue:
        raise RuntimeError("The tracking issue must be open before linking the PR")
    issue_id = issue["node_id"]
    pr_id = pr.get("node_id")
    if not pr_id:
        pr_id = client.request("GET", f"repos/{repository}/pulls/{pr['number']}")["node_id"]
    linked = closing_issue_ids(client, pr_id)
    if linked - {issue_id}:
        raise RuntimeError("PR already links another issue; a reviewer must resolve the links before proceeding")
    created = not linked
    if created:
        client.graphql("""
            mutation LinkRemediationIssue($issueId: ID!, $pullRequestIds: [ID!]!) {
              addCloseIssueReferences(input: {issueId: $issueId, pullRequestIds: $pullRequestIds}) {
                issue { id }
              }
            }
        """, {"issueId": issue_id, "pullRequestIds": [pr_id]})
        for attempt in range(3):
            if closing_issue_ids(client, pr_id) == {issue_id}:
                break
            if attempt == 2:
                raise RuntimeError("GitHub did not confirm exactly one formal issue link after linking")
            time.sleep(1)
    labels = {label["name"] for label in issue.get("labels", [])}
    return {"status": "verified", "created": created, "approval_required": "issue/approved" not in labels,
            "repository": source_repo, "number": source_number}


def scoped_issue_body(repository, pr, source_repo, source_number, marker):
    match = re.search(r"<!-- nspect-report:start -->\s*(.*?)\s*<!-- nspect-report:end -->", pr.get("body") or "", re.S)
    if not match:
        raise RuntimeError("Cannot create a scoped issue without the PR's managed remediation report")
    report_body = match[1].split(MARKER, 1)[0].strip()
    updated = re.search(r"^### Updated \([1-9][0-9]*\)\s*\n(.*?)(?=^### |\Z)", report_body, re.M | re.S)
    modules = sorted(re.findall(r"^- `([^`]+)`:", updated[1], re.M)) if updated else []
    if not modules:
        raise RuntimeError("A scoped issue must describe at least one successfully updated module")
    targets = report_body.split("###", 1)[0].strip()
    scope_hash = hashlib.sha256(json.dumps({"targets": targets, "modules": modules}, sort_keys=True).encode()).hexdigest()
    source_url = f"https://github.com/{source_repo}/issues/{source_number}"
    body = (f"{marker}\n\n<!-- nspect-partial-report:start -->\n"
            f"<!-- nspect-partial-scope-hash: {scope_hash} -->\n\n"
            f"Tracks only the dependency changes in {pr['html_url']}.\n\n"
            f"Original nSpect finding: {source_url}\n\n"
            "Merging the linked PR closes this scoped issue, not the original finding. "
            "The original finding remains open for remaining work and container-scan verification. "
            "A maintainer must review and approve this scoped issue separately.\n\n"
            f"{report_body}\n<!-- nspect-partial-report:end -->")
    return body, scope_hash


def remediation_tracking_issue(client, repository, pr, source_repo, source_number, partial):
    key = hashlib.sha256(f"{repository}:{pr['number']}".encode()).hexdigest()[:24]
    marker = f"<!-- nspect-partial-scope: {key} -->"
    # Use the authoritative issue listing: search indexing can lag a successful
    # issue creation and cause duplicate issues after an interrupted run.
    candidates = [issue for issue in client.pages(f"repos/{source_repo}/issues?state=all")
                  if "pull_request" not in issue and issue.get("number") != source_number
                  and marker in (issue.get("body") or "")]
    if len(candidates) > 1:
        raise RuntimeError("Multiple scoped tracking issues match this PR; human review is required")
    if not candidates and not partial:
        return source_number, False, None
    source = client.request("GET", f"repos/{source_repo}/issues/{source_number}")
    if source.get("state") != "open" or "pull_request" in source:
        raise RuntimeError("The original finding must remain open before preparing a scoped tracking issue")
    body, scope_hash = scoped_issue_body(repository, pr, source_repo, source_number, marker)
    if not candidates:
        issue = client.request("POST", f"repos/{source_repo}/issues", {
            "title": f"Scoped Go dependency remediation ({repository}#{pr['number']})", "body": body,
        })
        return issue["number"], True, source["node_id"]
    issue = client.request("GET", f"repos/{source_repo}/issues/{candidates[0]['number']}")
    if issue.get("state") != "open" or "pull_request" in issue:
        raise RuntimeError("The scoped tracking issue was closed; refusing to reopen or replace it automatically")
    existing = issue.get("body") or ""
    scope_marker = f"<!-- nspect-partial-scope-hash: {scope_hash} -->"
    if scope_marker not in existing and any(label["name"] == "issue/approved" for label in issue.get("labels", [])):
        raise RuntimeError("The approved scoped issue's scope changed; a maintainer must remove approval before it can be updated")
    pattern = r"<!-- nspect-partial-report:start -->.*?<!-- nspect-partial-report:end -->"
    generated = re.search(pattern, body, re.S)[0]
    if not re.search(pattern, existing, re.S):
        raise RuntimeError("The scoped issue's managed report is missing; human review is required")
    updated = re.sub(pattern, lambda _: generated, existing, count=1, flags=re.S)
    if updated != existing:
        client.request("PATCH", f"repos/{source_repo}/issues/{issue['number']}", {"body": updated})
    return issue["number"], True, source["node_id"]


def link_remediation_pr(client, repository, pr, source_repo, source_number, partial):
    issue_number, scoped, original_id = remediation_tracking_issue(client, repository, pr, source_repo, source_number, partial)
    if scoped:
        pr_id = pr.get("node_id")
        if not pr_id:
            pr_id = client.request("GET", f"repos/{repository}/pulls/{pr['number']}")["node_id"]
        linked = closing_issue_ids(client, pr_id)
        if original_id in linked:
            if linked != {original_id}:
                raise RuntimeError("PR has multiple closing issues; human review is required before moving its original finding link")
            client.graphql("""
                mutation MoveRemediationIssue($issueId: ID!, $pullRequestIds: [ID!]!) {
                  removeCloseIssueReferences(input: {issueId: $issueId, pullRequestIds: $pullRequestIds}) {
                    issue { id }
                  }
                }
            """, {"issueId": original_id, "pullRequestIds": [pr_id]})
            if closing_issue_ids(client, pr_id):
                raise RuntimeError("The original closing link remains; remove its closing keyword or resolve the link before merging a partial fix")
    link = ensure_issue_link(client, repository, pr, source_repo, issue_number)
    link["scoped"] = scoped
    return link


def issue_link_summary(link):
    if link["status"] != "verified":
        return "Formal issue linking blocked: " + link["reason"]
    prefix = "Formal issue link verified."
    if link.get("scoped"):
        prefix = "Formal link to scoped tracking issue verified. The original finding remains open."
    if link["approval_required"]:
        return prefix + " A maintainer must add issue/approved to the linked issue."
    return prefix + " The linked issue has maintainer approval."


def refresh_issue_check(client, repository, pr, link):
    marker = "<!-- nspect-issue-link-verified:"
    if link["status"] != "verified":
        return
    approval = "pending" if link["approval_required"] else "approved"
    if not link["created"] and f"{marker} {approval}:" in (pr.get("body") or ""):
        return
    # Linking from the issue does not reliably emit pull_request.edited. A real
    # body edit reruns the existing validator after the formal link is visible.
    body = re.sub(r"\n?<!-- nspect-issue-link-verified: (?:(?:pending|approved):)?\d+ -->", "", pr.get("body") or "").rstrip()
    body += f"\n\n{marker} {approval}:{time.time_ns()} -->\n"
    client.request("PATCH", f"repos/{repository}/pulls/{pr['number']}", {"body": body})
    pr["body"] = body


def publish(client, root, repository, base_branch, finding, modules, source_repo, source_number):
    branch = "nspect/" + finding.key
    owner = repository.split("/")[0]
    prs = client.pages(f"repos/{repository}/pulls?state=all&head={owner}:{branch}")
    open_prs = [p for p in prs if p["state"] == "open"]
    if len(open_prs) > 1:
        raise NeedsHuman("More than one open PR exists for this action item")
    previous = open_prs[0] if open_prs else None
    if not previous and prs:
        raise NeedsHuman("The remediation PR was already closed or merged; refusing to create a duplicate")
    base = checked(["git", "rev-parse", "HEAD"], root).strip()
    marker = state_marker(finding, base)
    partial = any(m.status in {"failed", "blocked"} for m in modules.values())
    body = report(finding, modules)[:50000] + "\n\n" + marker
    if source_repo == repository and not partial:
        body += f"\n\nFixes #{source_number}\n"
    start, end = "<!-- nspect-report:start -->", "<!-- nspect-report:end -->"
    generated = f"{start}\n{body}\n{end}"
    if previous:
        existing = previous.get("body") or ""
        if start not in existing or end not in existing or f'"key": "{finding.key}"' not in existing:
            raise NeedsHuman("Existing PR is not owned by this remediation tool")
        body = re.sub(re.escape(start) + r".*?" + re.escape(end), lambda _: generated, existing, count=1, flags=re.S)
    else:
        body = generated
    title = f"{'[partial] ' if partial else ''}fix(deps): remediate {finding.finding_id}"
    paths = checked(["git", "status", "--porcelain", "--untracked-files=all"], root).splitlines()
    changed = [line[3:] for line in paths]
    if not changed:
        return previous
    if any(Path(p).name not in {"go.mod", "go.sum"} or not (root / p).is_file()
           or (root / p).is_symlink() for p in changed):
        raise NeedsHuman("Remediation changed files outside the dependency manifest allowlist")
    # A full replacement is allowed only while the branch still contains solely bot commits.
    expected = previous["head"]["sha"] if previous else None
    if not previous:
        refs = checked(["git", "-c", "credential.helper=", "-c", "credential.helper=!gh auth git-credential",
                        "ls-remote", "--heads", "origin", "refs/heads/" + branch], root).strip()
        expected = refs.split()[0] if refs else None
    if expected:
        checked(["git", "-c", "credential.helper=", "-c", "credential.helper=!gh auth git-credential",
                 "fetch", "--quiet", "origin", branch], root)
        actual = checked(["git", "rev-parse", "FETCH_HEAD"], root).strip()
        if actual != expected:
            raise NeedsHuman("Remediation branch moved during validation; retry against its latest state")
        # Actions checkouts are shallow. Let GitHub compare ancestry rather than
        # mistaking missing local history for human commits on an older branch.
        comparison = client.request("GET", f"repos/{repository}/compare/{base}...{expected}")
        commits = comparison["commits"]
        if comparison["total_commits"] != len(commits) or any(
            "Nspect-Remediation: " + finding.key not in commit["commit"]["message"] for commit in commits
        ):
            raise NeedsHuman("Human commits found on the remediation branch; refusing to overwrite")
    checked(["git", "add", "--", *changed], root)
    checked(["git", "-c", "user.name=nSpect remediation", "-c", "user.email=nspect-remediation@users.noreply.github.com",
             "commit", "-s", "-m", title, "-m", "Nspect-Remediation: " + finding.key], root)
    lease = f"--force-with-lease=refs/heads/{branch}:{expected or ''}"
    checked(["git", "-c", "credential.helper=", "-c", "credential.helper=!gh auth git-credential",
             "push", lease, "origin", f"HEAD:refs/heads/{branch}"], root)
    if previous:
        pr = client.request("PATCH", f"repos/{repository}/pulls/{previous['number']}", {"title": title, "body": body})
    else:
        pr = client.request("POST", f"repos/{repository}/pulls", {"title": title, "body": body, "head": branch, "base": base_branch})
    teams = sorted({team.split("/")[1] for team in finding.teams if team.split("/")[0].lower() == owner.lower()})
    if teams:
        try:
            client.request("POST", f"repos/{repository}/pulls/{pr['number']}/requested_reviewers", {"team_reviewers": teams})
        except RuntimeError:
            # Publishing a useful fix must not depend on all owning teams having review access.
            print("Review request failed; ownership teams: " + ", ".join(finding.teams))
    return pr


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", type=Path, default=Path.cwd())
    parser.add_argument("--repository", default=os.environ.get("GITHUB_REPOSITORY", "dsx-ai-factory/run-ai"))
    parser.add_argument("--tracker", default=os.environ.get("NSPECT_TRACKER_REPOSITORY", ""))
    parser.add_argument("--issue", type=int)
    parser.add_argument("--finding", help="Only process this GHSA/CVE from the tracker")
    parser.add_argument("--issue-file", type=Path, help="Read an API-format issue snapshot for an offline run")
    parser.add_argument("--apply", action="store_true", help="Run tidy/build in a temporary checkout")
    parser.add_argument("--publish", action="store_true", help="Push a branch, upsert its PR, and update the tracking issue")
    parser.add_argument("--retry", action="store_true", help="Retry unchanged inputs, including previously partial fixes")
    parser.add_argument("--skip-tracker-comment", action="store_true", help="Publish from an issue snapshot when tracker writes are handled separately")
    parser.add_argument("--output", type=Path, default=Path("nspect-report.json"))
    parser.add_argument("--timeout", type=int, default=600)
    parser.add_argument("--budget-seconds", type=int, default=5400, help="Total validation budget; successful modules are still published when exhausted")
    args = parser.parse_args()
    if args.timeout <= 0 or args.budget_seconds < 0:
        parser.error("--timeout must be positive and --budget-seconds must be nonnegative")
    if args.publish and not args.apply:
        parser.error("--publish requires --apply")
    if args.finding and not re.fullmatch(r"(?:GHSA-[a-z0-9]{4}-[a-z0-9]{4}-[a-z0-9]{4}|CVE-\d{4}-\d{4,})", args.finding):
        parser.error("Invalid finding ID")
    if not re.fullmatch(r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+", args.repository):
        parser.error("Invalid repository")
    args.tracker = args.tracker or args.repository + "-internal"
    if not re.fullmatch(r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+", args.tracker):
        parser.error("Invalid tracker repository")
    read_client = GitHub(os.environ.get("NSPECT_TRACKER_TOKEN", os.environ.get("GH_TOKEN", "")))
    write_client = GitHub(os.environ.get("NSPECT_PUBLISH_TOKEN", os.environ.get("GH_TOKEN", "")))
    if args.issue_file:
        issues = [json.loads(args.issue_file.read_text())]
    elif args.issue:
        issues = [read_client.request("GET", f"repos/{args.tracker}/issues/{args.issue}")]
    else:
        labels = urllib.parse.quote(",".join(sorted(LABELS)))
        issues = read_client.pages(f"repos/{args.tracker}/issues?state=open&labels={labels}")
    root = args.root.resolve()
    base = checked(["git", "rev-parse", "HEAD"], root).strip()
    metadata = write_client.request("GET", f"repos/{args.repository}") if args.publish else {}
    results = []

    def save(records):
        args.output.parent.mkdir(parents=True, exist_ok=True)
        args.output.write_text(json.dumps(records, indent=2) + "\n")

    for issue in issues:
        if issue.get("state", "open") != "open" or "pull_request" in issue:
            continue
        if args.finding and not re.search(rf"^- \*\*Finding ID:\*\* {re.escape(args.finding)}\s*$", issue.get("body") or "", re.M):
            continue
        number = issue.get("number", args.issue)
        if not isinstance(number, int) or number <= 0:
            parser.error("Issue must have a positive number")
        if args.issue and number != args.issue:
            parser.error("Issue snapshot number does not match --issue")
        try:
            finding = parse_issue(issue)
            if args.finding and finding.finding_id != args.finding:
                continue
            if args.publish and not args.retry:
                branch = "nspect/" + finding.key
                prs = write_client.pages(f"repos/{args.repository}/pulls?state=open&head={args.repository.split('/')[0]}:{branch}")
                cached = next((p for p in prs if state_marker(finding, base) in (p.get("body") or "")), None)
                if cached:
                    record = {"status": "unchanged", "url": cached["html_url"]}
                    save(results + [record])
                    try:
                        partial = bool(re.search(r"^### (?:Failed|Blocked) \(", cached.get("body") or "", re.M))
                        record["issue_link"] = link_remediation_pr(
                            read_client, args.repository, cached, args.tracker, number, partial)
                        refresh_issue_check(write_client, args.repository, cached, record["issue_link"])
                    except RuntimeError as exc:
                        record.update(status="linking-failed", reason=str(exc))
                        save(results + [record])
                        raise
                    if record["issue_link"]["status"] != "verified":
                        record["status"] = "linking-blocked"
                    record["summary"] = f"Reused {cached['html_url']}. " + issue_link_summary(record["issue_link"])
                    results.append(record)
                    continue
            with tempfile.TemporaryDirectory(prefix="nspect-") as directory:
                work, baseline = Path(directory) / "work", Path(directory) / "baseline"
                clone(root, work)
                if args.publish:
                    checked(["git", "remote", "set-url", "origin", f"https://github.com/{args.repository}.git"], work)
                modules = discover(work, finding)
                if args.apply:
                    clone(root, baseline)
                    execute(work, baseline, modules, finding, args.timeout, args.budget_seconds)
                summary = report(finding, modules)
                prepared = {"finding": asdict(finding), "modules": [asdict(m) for m in modules.values()],
                            "url": None, "summary": summary}
                save(results + [prepared])
                pr = None
                if args.publish and any(m.status == "updated" for m in modules.values()):
                    phase = "publication"
                    try:
                        pr = publish(write_client, work, args.repository, metadata["default_branch"], finding, modules,
                                     args.tracker, number)
                        prepared["url"] = pr["html_url"] if pr else None
                        save(results + [prepared])
                        if pr:
                            phase = "issue linking"
                            partial = any(m.status in {"failed", "blocked"} for m in modules.values())
                            prepared["issue_link"] = link_remediation_pr(
                                read_client, args.repository, pr, args.tracker, number, partial)
                            refresh_issue_check(write_client, args.repository, pr, prepared["issue_link"])
                            if prepared["issue_link"]["status"] != "verified":
                                prepared["status"] = "linking-blocked"
                            else:
                                prepared["status"] = "pending-approval" if prepared["issue_link"]["approval_required"] else "published"
                            summary += "\n\n" + issue_link_summary(prepared["issue_link"])
                            prepared["summary"] = summary
                    except RuntimeError as exc:
                        prepared.update(status="linking-failed" if phase == "issue linking" else "publish-failed", reason=str(exc))
                        save(results + [prepared])
                        print(summary, flush=True)
                        if not args.skip_tracker_comment:
                            message = f"Prepared dependency changes, but {phase} failed: {exc}\n\n" + summary
                            if prepared["url"]:
                                message = f"PR: {prepared['url']}\n\n" + message
                            try:
                                upsert_comment(read_client, args.tracker, number, message[:60000], finding.key)
                            except RuntimeError as tracker_error:
                                prepared["tracker_error"] = str(tracker_error)
                                save(results + [prepared])
                                print(f"Tracker notification failed: {tracker_error}", flush=True)
                        raise
                prepared["url"] = pr["html_url"] if pr else None
                save(results + [prepared])
                if args.publish and not args.skip_tracker_comment:
                    message = (f"Prepared {pr['html_url']}\n\n" if pr else "No publishable changes. Human review may be needed.\n\n") + summary
                    if args.tracker != args.repository:
                        message += private_details(modules)
                    message = message[:60000]
                    upsert_comment(read_client, args.tracker, number, message, finding.key)
                results.append(prepared)
        except NeedsHuman as exc:
            results.append({"status": "needs-human", "reason": str(exc)})
            if args.publish and not args.skip_tracker_comment:
                key = hashlib.sha256(f"{args.tracker}:{number}".encode()).hexdigest()[:24]
                upsert_comment(read_client, args.tracker, number, f"Needs human remediation: {exc}", key)
    save(results)
    for result in results:
        print(result.get("summary") or json.dumps(result))
    if any(result.get("status") == "linking-blocked" for result in results):
        raise RuntimeError("Formal issue linking requires human action; see the remediation report")
    if args.finding and not results:
        raise NeedsHuman("No matching open finding found in the tracker")


if __name__ == "__main__":
    main()
