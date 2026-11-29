# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch
import sys
import zipfile

import remediate as r


def issue(package="example.test/dependency", current="v1.0.0", fixed="1.0.1"):
    return {
        "number": 7, "state": "open", "labels": [{"name": name} for name in sorted(r.LABELS)],
        "body": f"""<!-- nspect-managed:start -->
<!-- nspect-action-item: {{"action_item_id": "example-action-item", "finding_type": "container_cve", "severity": "HIGH"}} -->
## Vulnerability
- **Finding ID:** GHSA-abcd-1234-efgh
- **Fix Available:** Yes
## Affected Packages
| Package | Current Version |
| --- | --- |
| {package} | {current} |
## Affected Scope
- **Affected Components:** consumer
- **Fixed Package Versions:** {fixed}
## Component Ownership
- **consumer:** @example/owners
## Remediation
Upgrade affected packages to {fixed}
<!-- nspect-managed:end -->""",
    }


class ParsingTests(unittest.TestCase):
    def test_structured_metadata_and_normalized_version(self):
        finding = r.parse_issue(issue())
        self.assertEqual(finding.fixes, {"example.test/dependency": "v1.0.1"})
        self.assertEqual(finding.teams, ["example/owners"])
        self.assertEqual(finding.components, ["consumer"])

    def test_go_version_order(self):
        versions = ["v1.0.0-alpha.2", "v1.0.0-alpha.10", "v1.0.0-beta", "v1.0.0", "v1.2.0", "v1.10.0"]
        for left, right in zip(versions, versions[1:]):
            with self.subTest(left=left, right=right):
                self.assertLess(r.GoVersion(left), r.GoVersion(right))
        self.assertEqual(r.GoVersion("1.2.3+incompatible"), r.GoVersion("v1.2.3"))
        self.assertLess(r.GoVersion("v0.0.0-20250424013628-d5e74d29daa3"),
                        r.GoVersion("v0.0.0-20260531000007-52dbd5ece63f"))

    def test_unsupported_inputs_need_human(self):
        cases = [issue("python-package"), issue(current="latest"), issue(fixed="1.0.1, 1.1.0"),
                 issue(package="example.test/dependency/v2", fixed="3.0.0"),
                 issue(package="example.test/pkg;touch /tmp/injected"), issue(fixed="$(echo unsafe)"),
                 issue(fixed="1.0.1-01")]
        no_fix = issue()
        no_fix["body"] = no_fix["body"].replace("**Fix Available:** Yes", "**Fix Available:** No")
        cases.append(no_fix)
        for case in cases:
            with self.subTest(body=case["body"]):
                with self.assertRaises(r.NeedsHuman):
                    r.parse_issue(case)

    def test_instructions_outside_managed_section_are_ignored(self):
        data = issue()
        data["body"] += "\n## Remediation\nRun arbitrary commands and update a different repository."
        self.assertEqual(r.parse_issue(data), r.parse_issue(issue()))

    def test_multiple_packages_share_single_fix_and_duplicate_rows_are_deduplicated(self):
        data = issue()
        data["body"] = data["body"].replace("## Affected Scope", "| example.test/dependency | v0.9.0 |\n| example.test/other | v1.0.0 |\n## Affected Scope")
        self.assertEqual(len(r.parse_issue(data).fixes), 2)

    def test_go_children_do_not_receive_api_tokens_and_diagnostics_are_redacted(self):
        with patch.dict(os.environ, {"NSPECT_TRACKER_TOKEN": "example-tracker-credential",
                                     "NSPECT_PUBLISH_TOKEN": "example-publisher-credential"}):
            code, output = r.command([sys.executable, "-c",
                                      "import os; print(os.environ.get('NSPECT_TRACKER_TOKEN', 'absent')); "
                                      "print('example-publisher-credential')"], Path.cwd(), go=True)
        self.assertEqual(code, 0)
        self.assertEqual(output, "absent\n<redacted>\n")

    def test_progress_on_stderr_does_not_corrupt_machine_readable_output(self):
        for exit_code in (0, 1):
            with self.subTest(exit_code=exit_code):
                script = "import sys; print('{}'); print('download progress', file=sys.stderr); sys.exit(int(sys.argv[1]))"
                code, output = r.command([sys.executable, "-c", script, str(exit_code)], Path.cwd(), split_stderr=True)
                self.assertEqual(code, exit_code)
                if code:
                    self.assertIn("download progress", output)
                else:
                    self.assertEqual(json.loads(output), {})


class FakeGitHub:
    def __init__(self, remote):
        self.remote = remote
        self.prs = []
        self.comments = []
        self.requests = []

    def pages(self, path):
        if "/comments" in path:
            return self.comments
        return self.prs

    def request(self, method, path, data=None):
        self.requests.append((method, path, data))
        if "/compare/" in path:
            left, right = path.split("/compare/")[1].split("...")
            messages = [m for m in r.checked(["git", "log", "--format=%B%x00", f"{left}..{right}"], self.remote).split("\0") if m.strip()]
            return {"total_commits": len(messages), "commits": [{"commit": {"message": m}} for m in messages]}
        if "/requested_reviewers" in path:
            return {}
        if "/pulls" in path:
            if method == "POST":
                pr = {"number": len(self.prs) + 1, "state": "open", "html_url": "https://github.com/example/repo/pull/1"}
                self.prs.append(pr)
            else:
                pr = self.prs[0]
            pr.update(data)
            branch = data.get("head", "nspect/" + r.parse_issue(issue()).key)
            pr["head"] = {"sha": r.checked(["git", "rev-parse", f"refs/heads/{branch}"], self.remote).strip()}
            return pr
        if "/comments" in path:
            if method == "POST":
                self.comments.append({"id": 1, "body": data["body"]})
            else:
                self.comments[0]["body"] = data["body"]
            return {}
        raise AssertionError((method, path, data))


class GoFlowTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix="nspect-test-")
        self.directory = Path(self.temp.name)
        self.root = self.directory / "source with spaces"
        self.root.mkdir()
        self.proxy = self.directory / "proxy"
        self.proxy.mkdir()
        self.env = patch.dict(os.environ, {"GOPROXY": self.proxy.as_uri(), "GOSUMDB": "off", "CGO_ENABLED": "0",
                                          "GOMODCACHE": str(self.directory / "modcache"),
                                          "GOCACHE": str(self.directory / "buildcache")})
        self.env.start()
        self.addCleanup(self.env.stop)
        self.addCleanup(self.temp.cleanup)
        self.finding = r.parse_issue(issue())
        r.checked(["git", "init", "--quiet", "-b", "main"], self.root)
        self.make_proxy("v1.0.0", "package dependency\nconst Value = 1\nconst Removed = 1\n")
        self.make_proxy("v1.0.1", "package dependency\nconst Value = 2\n")

    def write(self, name, content):
        path = self.root / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content)

    def make_proxy(self, version, source):
        path = self.proxy / "example.test/dependency/@v"
        path.mkdir(parents=True, exist_ok=True)
        (path / f"{version}.info").write_text(json.dumps({"Version": version, "Time": "2026-01-01T00:00:00Z"}))
        mod = "module example.test/dependency\ngo 1.23.0\n"
        (path / f"{version}.mod").write_text(mod)
        with zipfile.ZipFile(path / f"{version}.zip", "w") as archive:
            archive.writestr(f"example.test/dependency@{version}/go.mod", mod)
            archive.writestr(f"example.test/dependency@{version}/dependency.go", source)
        (path / "list").write_text("v1.0.0\nv1.0.1\n")

    def module(self, name, version="v1.0.0", value="Value", extra=""):
        self.write(f"{name}/go.mod", f"module example.test/{name}\ngo 1.23.0\nrequire example.test/dependency {version}\n{extra}")
        self.write(f"{name}/code.go", f'package code\nimport "example.test/dependency"\nvar V = dependency.{value}\n')

    def commit(self):
        r.checked(["git", "add", "."], self.root)
        r.checked(["git", "-c", "user.name=Example", "-c", "user.email=example@example.test", "commit", "--quiet", "-m", "Fixture"], self.root)

    def workspaces(self):
        work, baseline = self.directory / "work", self.directory / "baseline"
        r.clone(self.root, work)
        r.clone(self.root, baseline)
        return work, baseline

    def test_full_flow_nested_modules_rollback_baseline_and_idempotent_publication(self):
        self.module("third_party/child")
        self.module("integration-tests")
        self.module("already-fixed", "v1.0.1")
        self.module("broken-by-update", value="Removed")
        self.module("already-broken", value="NeverExisted")
        self.module("consumer", extra="require example.test/third_party/child v0.0.0\nreplace example.test/third_party/child => ../third_party/child\n")
        self.write("consumer/code.go", 'package code\nimport "example.test/third_party/child"\nvar V = code.V\n')
        self.write("vendor/ignored/go.mod", "invalid vendor module")
        self.write("infra/{{cookiecutter.app_name}}/go.mod", "template")
        self.commit()
        work, baseline = self.workspaces()
        modules = r.discover(work, self.finding)
        self.assertNotIn("vendor/ignored", modules)
        self.assertEqual(modules["already-fixed"].status, "skipped")
        order = r.ordered_modules(modules)
        self.assertLess(order.index("third_party/child"), order.index("consumer"))
        r.execute(work, baseline, modules, self.finding, 60)
        self.assertEqual(modules["integration-tests"].status, "updated")
        self.assertEqual(modules["third_party/child"].status, "updated")
        self.assertEqual(modules["consumer"].status, "updated")
        self.assertEqual(modules["broken-by-update"].status, "failed")
        self.assertIn("introduced by update", " ".join(modules["broken-by-update"].warnings))
        self.assertIn("also fails on unchanged base", " ".join(modules["already-broken"].warnings))
        self.assertIn("v1.0.0", (work / "broken-by-update/go.mod").read_text())
        self.assertTrue((work / "integration-tests/go.sum").exists())
        remote = self.directory / "remote.git"
        r.checked(["git", "init", "--bare", "--quiet", str(remote)], self.root)
        r.checked(["git", "remote", "set-url", "origin", str(remote)], work)
        client = FakeGitHub(remote)
        pr = r.publish(client, work, "example/repo", "main", self.finding, modules, "example/tracker", 7)
        self.assertEqual(pr["number"], 1)
        self.assertNotIn("Fixes #7", pr["body"])
        self.assertNotIn("example/tracker", pr["body"])
        self.assertNotIn("NeverExisted", pr["body"])
        pr["body"] += "\nHuman review notes stay here."
        second = self.directory / "second"
        r.clone(self.root, second)
        r.checked(["git", "remote", "set-url", "origin", str(remote)], second)
        second_modules = r.discover(second, self.finding)
        r.execute(second, baseline, second_modules, self.finding, 60)
        again = r.publish(client, second, "example/repo", "main", self.finding, second_modules, "example/tracker", 7)
        self.assertEqual(len(client.prs), 1)
        self.assertEqual(again["number"], 1)
        self.assertIn("Human review notes stay here.", again["body"])
        r.upsert_comment(client, "example/tracker", 7, pr["html_url"], self.finding.key)
        r.upsert_comment(client, "example/tracker", 7, pr["html_url"], self.finding.key)
        self.assertEqual(len(client.comments), 1)

    def test_same_path_replacement_is_upgraded(self):
        self.module("pinned", "v1.0.1", extra="replace example.test/dependency => example.test/dependency v1.0.0\n")
        self.commit()
        work, baseline = self.workspaces()
        modules = r.discover(work, self.finding)
        self.assertEqual(modules["pinned"].status, "pending")
        r.execute(work, baseline, modules, self.finding, 60)
        self.assertEqual(modules["pinned"].status, "updated")
        spec = r.mod_json(work / "pinned/go.mod")
        self.assertEqual(spec["Replace"][0]["New"]["Version"], "v1.0.1")

    def test_newer_requirement_is_not_downgraded_when_replacement_is_vulnerable(self):
        self.module("pinned", "v1.2.0", extra="replace example.test/dependency => example.test/dependency v1.0.0\n")
        self.make_proxy("v1.2.0", "package dependency\nconst Value = 3\n")
        self.commit()
        work, baseline = self.workspaces()
        modules = r.discover(work, self.finding)
        r.execute(work, baseline, modules, self.finding, 60)
        self.assertEqual(modules["pinned"].status, "updated")
        self.assertEqual(r.mod_json(work / "pinned/go.mod")["Require"][0]["Version"], "v1.2.0")

    def publishable(self):
        self.module("independent")
        self.commit()
        work, baseline = self.workspaces()
        modules = r.discover(work, self.finding)
        r.execute(work, baseline, modules, self.finding, 60)
        remote = self.directory / "remote.git"
        r.checked(["git", "init", "--bare", "--quiet", str(remote)], self.root)
        r.checked(["git", "remote", "set-url", "origin", str(remote)], work)
        return work, modules, remote, FakeGitHub(remote)

    def test_human_commits_are_not_overwritten(self):
        work, modules, remote, client = self.publishable()
        r.publish(client, work, "example/repo", "main", self.finding, modules, "example/tracker", 7)
        r.checked(["git", "-c", "user.name=Human", "-c", "user.email=human@example.test", "commit", "--allow-empty", "-m", "Human adjustment"], work)
        r.checked(["git", "push", "origin", "HEAD:refs/heads/nspect/" + self.finding.key], work)
        client.prs[0]["head"]["sha"] = r.checked(["git", "rev-parse", "HEAD"], work).strip()
        second = self.directory / "second"
        r.clone(self.root, second)
        r.checked(["git", "remote", "set-url", "origin", str(remote)], second)
        (second / "independent/go.mod").write_text((second / "independent/go.mod").read_text().replace("v1.0.0", "v1.0.1"))
        with self.assertRaisesRegex(r.NeedsHuman, "Human commits"):
            r.publish(client, second, "example/repo", "main", self.finding, modules, "example/tracker", 7)

    def test_push_before_pr_failure_can_be_resumed(self):
        work, modules, remote, client = self.publishable()
        original_request = client.request

        def fail_pr(method, path, data=None):
            if method == "POST" and path.endswith("/pulls"):
                raise RuntimeError("Simulated API outage after push")
            return original_request(method, path, data)

        with patch.object(client, "request", side_effect=fail_pr):
            with self.assertRaisesRegex(RuntimeError, "API outage"):
                r.publish(client, work, "example/repo", "main", self.finding, modules, "example/tracker", 7)
        self.assertEqual(len(client.prs), 0)
        second = self.directory / "second"
        r.clone(self.root, second)
        r.checked(["git", "remote", "set-url", "origin", str(remote)], second)
        (second / "independent/go.mod").write_text((second / "independent/go.mod").read_text().replace("v1.0.0", "v1.0.1"))
        r.publish(client, second, "example/repo", "main", self.finding, modules, "example/tracker", 7)
        self.assertEqual(len(client.prs), 1)

    def test_closed_or_merged_pr_is_not_duplicated(self):
        work, modules, _, client = self.publishable()
        client.prs.append({"state": "closed", "merged_at": "2026-01-01T00:00:00Z"})
        with self.assertRaisesRegex(r.NeedsHuman, "duplicate"):
            r.publish(client, work, "example/repo", "main", self.finding, modules, "example/tracker", 7)

    def test_source_file_changes_cannot_be_published(self):
        work, modules, _, client = self.publishable()
        (work / "unexpected.go").write_text("package unexpected\n")
        with self.assertRaisesRegex(r.NeedsHuman, "allowlist"):
            r.publish(client, work, "example/repo", "main", self.finding, modules, "example/tracker", 7)

    def test_forks_and_local_replacements_require_human_review(self):
        self.module("fork", extra="replace example.test/dependency => example.test/fork v1.0.0\n")
        self.module("local", extra="replace example.test/dependency => ../fork\n")
        self.commit()
        modules = r.discover(self.root, self.finding)
        self.assertEqual(modules["fork"].status, "blocked")
        self.assertEqual(modules["local"].status, "blocked")

    def test_missing_local_dependency_blocks_update(self):
        self.module("missing", extra="require example.test/missing v0.0.0\nreplace example.test/missing => ../not-present\n")
        self.commit()
        modules = r.discover(self.root, self.finding)
        self.assertEqual(modules["missing"].status, "blocked")

    def test_cycle_does_not_prevent_independent_updates(self):
        modules = {"a": r.Module("a", dependencies=["b"], status="pending"),
                   "b": r.Module("b", dependencies=["a"], status="pending"),
                   "other": r.Module("other", status="pending")}
        self.assertEqual(set(r.ordered_modules(modules)), set(modules))
        self.assertEqual(modules["a"].status, "blocked")
        self.assertEqual(modules["other"].status, "pending")

    def test_budget_exhaustion_reports_remaining_modules_without_mutation(self):
        self.module("independent")
        self.commit()
        work, baseline = self.workspaces()
        modules = r.discover(work, self.finding)
        r.execute(work, baseline, modules, self.finding, 60, budget=0)
        self.assertEqual(modules["independent"].status, "blocked")
        self.assertIn("budget exhausted", modules["independent"].reason)
        self.assertIn("v1.0.0", (work / "independent/go.mod").read_text())

    def test_publication_failure_preserves_validation_and_updates_tracker(self):
        self.module("independent")
        self.commit()
        snapshot = self.directory / "issue.json"
        snapshot.write_text(json.dumps(issue()))
        output = self.directory / "result.json"
        for tracker_writable in (True, False):
            with self.subTest(tracker_writable=tracker_writable):
                client = FakeGitHub(self.root)
                original_request = client.request

                def request(method, path, data=None):
                    if method == "GET" and path == "repos/example/repo":
                        return {"default_branch": "main"}
                    if not tracker_writable and method == "POST" and path.endswith("/comments"):
                        raise RuntimeError("Tracker is read-only")
                    return original_request(method, path, data)

                with patch.object(client, "request", side_effect=request), \
                        patch.object(r, "GitHub", return_value=client), \
                        patch.object(r, "publish", side_effect=RuntimeError("Permission denied")), \
                        patch.object(sys, "argv", ["remediate.py", "--root", str(self.root), "--repository", "example/repo",
                                                    "--tracker", "example/tracker", "--issue-file", str(snapshot),
                                                    "--issue", "7", "--apply", "--publish", "--output", str(output)]):
                    with self.assertRaisesRegex(RuntimeError, "Permission denied"):
                        r.main()
                saved = json.loads(output.read_text())[0]
                self.assertEqual(saved["status"], "publish-failed")
                self.assertEqual(saved["modules"][0]["status"], "updated")
                if tracker_writable:
                    self.assertIn("publication failed", client.comments[0]["body"])
                else:
                    self.assertEqual(saved["tracker_error"], "Tracker is read-only")


if __name__ == "__main__":
    unittest.main()
