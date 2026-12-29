#!/usr/bin/env python3

# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

"""Tests for release_issues.py. Run with `make -C .github test`."""

from __future__ import annotations

import contextlib
import io
import json
import re
import unittest
from unittest import mock

import release_issues as ri

HOME = "acme/product"
PRIVATE = "acme/tracker"


class FixedIn(unittest.TestCase):
    def test_merge(self):
        for name, current, tag, prefix, want in [
            ("empty", "", "3.0.5", "", "3.0.5"),
            ("second line", "3.0.5", "2.26.12", "", "3.0.5, 2.26.12"),
            ("newer tag replaces", "3.0.5, 2.26.12", "3.0.7", "", "3.0.7, 2.26.12"),
            ("older tag does not", "3.0.7", "3.0.5", "", "3.0.7"),
            ("numeric order", "3.0.9", "3.0.10", "", "3.0.10"),
            ("same tag", "3.0.5", "3.0.5", "", "3.0.5"),
            ("manual text kept", "3.0.5, see notes", "3.0.6", "", "3.0.6, see notes"),
            ("prefix", "v0.18.9", "v0.18.13", "v", "v0.18.13"),
            ("pre-release then release", "v0.2.0-beta1", "v0.2.0", "v", "v0.2.0"),
            ("pre-release numbers", "v0.1.0-alpha.9", "v0.1.0-alpha.17", "v", "v0.1.0-alpha.17"),
        ]:
            with self.subTest(name):
                self.assertEqual(ri.merge_fixed_in(current, tag, prefix), want)


class PickStart(unittest.TestCase):
    @staticmethod
    def releases(*tags):
        return [{"tag_name": t.rstrip("*"), "body": ri.START_MARKER if t.endswith("*") else ""} for t in tags]

    def test_pick(self):
        for name, tag, tags, want in [
            ("skips a failed release", "3.0.5", ["3.0.5", "3.0.4", "3.0.3*", "3.0.2*"], "3.0.3"),
            ("ignores newer and saas", "3.0.5", ["3.0.6*", "3.0.4-saas.1*", "3.0.3*"], "3.0.3"),
            ("other line is not used", "3.0.5", ["3.0.4", "2.26.9*"], None),
            ("first of a line", "3.1.0", ["3.0.1*", "3.0.0", "2.26.9*"], "3.0.0"),
            ("nothing older", "1.0.0", ["1.0.0"], None),
        ]:
            with self.subTest(name):
                self.assertEqual(ri.pick_start(tag, self.releases(*tags))[0], want)

    def test_preview_without_processed_release(self):
        releases = self.releases("3.0.5", "3.0.4", "3.0.3")
        self.assertEqual(ri.pick_start("3.0.5", releases, preview=True)[0], "3.0.4")

    def test_rerun_keeps_its_range(self):
        releases = self.releases("3.0.5", "3.0.4*", "3.0.3*")
        releases[0]["body"] = ri.render_section([], HOME, "3.0.3")
        self.assertEqual(ri.pick_start("3.0.5", releases)[0], "3.0.3")


class References(unittest.TestCase):
    def test_backports(self):
        for text, want in [
            ("Backport of #8991 to `release-3.0`.", {(HOME, 8991)}),
            ("**Backport:** https://github.com/acme/product/pull/12", {(HOME, 12)}),
            ("Backport: https://api.github.com/repos/acme/product/pulls/12", {(HOME, 12)}),
            ("RUN-1: backport acme/other#5746 to `v2.26`. See #9", {("acme/other", 5746)}),
            ("Cherry-picked from acme/other#6493", {("acme/other", 6493)}),
            ("Backport of [acme/other#420](https://github.com/acme/other/pull/420)", {("acme/other", 420)}),
            ("Backports #1, #2 and #3", {(HOME, 1), (HOME, 2), (HOME, 3)}),
            ("This is not a cherry-pick of acme/other#8991: no such endpoint.", set()),
            ("Follow-up to #7", set()),
            ("Backport the fix to v2.25.", set()),
            (None, set()),
        ]:
            with self.subTest(text):
                self.assertEqual(ri.parse_refs(text, HOME), want)

    def test_closing(self):
        for text, want in [
            ("Closes #7520", {(HOME, 7520)}),
            ("Fixes acme/tracker#3", {(PRIVATE, 3)}),
            ("Resolves: https://github.com/acme/tracker/issues/4", {(PRIVATE, 4)}),
            ("Closes [acme/tracker#182](https://github.com/acme/tracker/issues/388)", {(PRIVATE, 388)}),
            ("Relates to #5", set()),
            ("Prefixes #5", set()),
        ]:
            with self.subTest(text):
                self.assertEqual(ri.parse_closing(text, HOME), want)


class Notes(unittest.TestCase):
    section = ri.render_section([ri.Issue(HOME, 1, True, {(HOME, 2)})], HOME, "3.0.3")

    def test_append_then_replace(self):
        once = ri.splice_section("Hello\r\nworld", self.section)
        self.assertTrue(once.startswith("Hello\nworld\n\n" + ri.START_MARKER))
        self.assertIn("* #1 via #2", once)
        self.assertEqual(ri.splice_section(once, self.section), once)
        self.assertTrue(ri.splice_section(once + "\ntail", self.section).endswith("\ntail"))

    def test_too_long_falls_back(self):
        body = ri.splice_section("x" * (ri.MAX_BODY - 150), self.section + "y" * 200)
        self.assertLessEqual(len(body), ri.MAX_BODY)
        self.assertIn(ri.START_MARKER, body)
        self.assertIn("issues.json", body)
        tight = ri.splice_section("x" * (ri.MAX_BODY - 110), self.section)
        self.assertLessEqual(len(tight), ri.MAX_BODY)
        self.assertIn(ri.START_MARKER, tight)
        with self.assertRaises(ri.ApiError):
            ri.splice_section("x" * ri.MAX_BODY, self.section)


def pull(number, *, title="fix: x", body="", issues=(), author="dev", bot=False):
    return {
        "number": number,
        "title": title,
        "body": body,
        "repository": {"nameWithOwner": HOME},
        "author": {"__typename": "Bot" if bot else "User", "login": author},
        "closingIssuesReferences": {"nodes": list(issues)},
    }


def issue(number, repo=HOME):
    return {
        "number": number,
        "repository": {"nameWithOwner": repo, "visibility": "PUBLIC" if repo == HOME else "PRIVATE"},
    }


class FakeGitHub:
    """Answers the calls release_issues makes and keeps what it writes."""

    token = name = "fake"

    def __init__(self, *, visibility="public", field_visibility="RESTRICTED"):
        self.visibility = visibility
        self.field_visibility = field_visibility
        self.release_body = "Notes"
        self.asset = None
        self.values, self.comments, self.writes = {}, {}, []
        self.fail_issue = None
        self.can_set = True
        self.sees_field = True
        self.pulls = {
            # sha of the commit on the release branch -> its PR
            10: pull(10, title="[3.0] fix: a (#1)", body="Backport of #1"),
            1: pull(1, issues=[issue(101)]),
            11: pull(11, issues=[issue(7, PRIVATE)]),
            12: pull(12, body="Closes #102"),
            13: pull(13, author="deps-user"),
            14: pull(14, title='Revert "fix: b (#15)" (#14)'),
            15: pull(15, issues=[issue(103)]),
            16: pull(16, bot=True),
            17: pull(17),
            18: pull(18, issues=[issue(104)]),
        }
        self.commits = {f"{n:040x}": n for n in (10, 11, 12, 13, 14, 16, 17)}
        # Commits pushed without a PR: sha -> message.
        self.direct = {}
        # PR 18 is on the default branch; 17 is its cherry-pick and only git says so.
        self.default_branch = {f"{18:040x}": 18}
        self.trailers = {17: f"\n\n(cherry picked from commit {18:040x})"}

    def paginate(self, path):
        if path.endswith("/releases"):
            return iter(
                [
                    {"tag_name": "3.0.5", "body": self.release_body},
                    {"tag_name": "3.0.4", "body": ""},
                    {"tag_name": "3.0.3", "body": ri.START_MARKER},
                ]
            )
        if path.endswith("/assets"):
            return iter([{"id": 1, "name": ri.ASSET_NAME}] if self.asset else [])
        return iter(self.comments.get(path, []))

    def request(self, method, url, body=None, content_type=None):
        if method != "GET":
            if self.fail_issue and f"/issues/{self.fail_issue}/" in url:
                raise ri.ApiError(403, "forbidden")
            self.writes.append((method, url))
        if "/compare/" in url:
            commits = [
                {"sha": s, "commit": {"message": self.pulls[n]["title"] + self.trailers.get(n, "")}}
                for s, n in self.commits.items()
            ] + [{"sha": s, "commit": {"message": m}} for s, m in self.direct.items()]
            return {"commits": commits, "total_commits": len(commits)}
        if url.endswith("/issue-field-values"):
            self.values[url] = body["issue_field_values"][0]["value"]
        elif url.endswith("/comments"):
            self.comments.setdefault(url, []).append({"id": 1, "body": body["body"]})
        elif "/assets?name=" in url:
            self.asset = json.loads(body)
        elif "/releases/tags/" in url:
            return {"id": 9, "body": self.release_body}
        elif method == "PATCH" and url.endswith("/releases/9"):
            self.release_body = body["body"]
        elif url == f"/repos/{HOME}":
            return {"visibility": self.visibility}
        return None

    def graphql(self, query, variables=None):
        if "viewerCanSetFields" in query:
            return {"repository": {"issue": {"viewerCanSetFields": self.can_set}}}
        if "issueFields(" in query:
            text = {"name": "Fixed in", "fullDatabaseId": "5", "visibility": self.field_visibility}
            return {"repository": {"issueFields": {"nodes": [{}, text] if self.sees_field else [{}]}}}
        if "issueFieldValues" in query:
            url = f"/repos/{variables['o']}/{variables['n']}/issues/{variables['i']}/issue-field-values"
            node = {"value": self.values.get(url, ""), "field": {"name": "Fixed in"}}
            return {"repository": {"issue": {"issueFieldValues": {"nodes": [{}, node]}}}}
        if "associatedPullRequests" in query:
            result = {}
            for alias, sha in re.findall(r'(c\d+): object\(oid: "(\w+)"\)', query):
                if sha in self.direct:
                    result[alias] = {"associatedPullRequests": {"nodes": []}}
                    continue
                own = {
                    "number": {**self.commits, **self.default_branch}[sha],
                    "merged": True,
                    "repository": {"nameWithOwner": HOME},
                    "mergeCommit": {"oid": sha},
                }
                # An open PR whose branch contains the commit.
                stray = {**own, "number": 999, "merged": False, "mergeCommit": None}
                result[alias] = {"associatedPullRequests": {"nodes": [stray, own]}}
            return {"repository": result}
        result = {}
        for alias, kind, number in re.findall(r"(n\d+): repository\([^)]*\) \{ (\w+)\(number: (\d+)\)", query):
            found = self.pulls.get(int(number)) if kind == "pullRequest" else issue(int(number))
            result[alias] = {kind: found}
        return result


class EndToEnd(unittest.TestCase):
    def setUp(self):
        patcher = mock.patch.object(ri.time, "sleep")
        patcher.start()
        self.addCleanup(patcher.stop)

    def run_tool(self, api, *extra, clients=None):
        args = ri.parse_args(["--repo", HOME, "--tag", "3.0.5", "--exempt-authors", "deps-user", *extra])
        out = io.StringIO()
        with contextlib.redirect_stdout(out), mock.patch.dict(ri.os.environ, {"GITHUB_STEP_SUMMARY": ""}):
            code = ri.run(args, clients or [api])
        return code, out.getvalue()

    def test_dry_run_writes_nothing(self):
        api = FakeGitHub()
        code, out = self.run_tool(api)
        self.assertEqual((code, api.writes), (0, []))
        self.assertIn("`3.0.3..3.0.5`", out)
        self.assertIn(f"{HOME}#101", out)
        self.assertIn(f"{HOME}#102", out)

    def test_original_known_only_from_cherry_pick_trailer(self):
        _, out = self.run_tool(FakeGitHub())
        self.assertIn(f"| {HOME}#104 | {HOME}#17 |", out)

    def test_revert_does_not_credit_the_reverted_issue(self):
        _, out = self.run_tool(FakeGitHub())
        self.assertNotIn("#103", out)
        self.assertIn(f"(1):** {HOME}#14", out)

    def test_commit_without_pr(self):
        api = FakeGitHub()
        api.pulls[19] = pull(19, issues=[issue(105)])
        api.default_branch[f"{19:040x}"] = 19
        api.direct = {
            "a" * 40: f"fix: d\n\n(cherry picked from commit {19:040x})",
            "b" * 40: 'Revert "fix: b (#15)"',
        }
        _, out = self.run_tool(api)
        self.assertIn(f"| {HOME}#105 | {HOME}#19 |", out)
        self.assertNotIn("#103", out)
        self.assertIn("**No pull request:** bbbbbbbbbb", out)

    def test_dry_run_reports_missing_access(self):
        api = FakeGitHub()
        self.assertIn("| ready |", self.run_tool(api)[1])
        api.can_set = False
        self.assertIn("NOT WRITABLE", self.run_tool(api)[1])

    def test_field_value_is_not_logged(self):
        api = FakeGitHub()
        api.values[f"/repos/{HOME}/issues/101/issue-field-values"] = "2.26.12, customer note"
        _, out = self.run_tool(api, "--write")
        self.assertEqual(api.values[f"/repos/{HOME}/issues/101/issue-field-values"], "3.0.5, 2.26.12, customer note")
        self.assertNotIn("2.26.12", out)
        self.assertNotIn("customer note", out)

    def test_token_that_cannot_see_the_field_does_not_overwrite_it(self):
        url = f"/repos/{HOME}/issues/101/issue-field-values"
        blind, seeing = FakeGitHub(), FakeGitHub()
        blind.sees_field = False
        seeing.values[url] = "2.26.12"
        self.assertIn("| ready |", self.run_tool(blind, clients=[blind, seeing])[1])
        code, _ = self.run_tool(blind, "--write", clients=[blind, seeing])
        self.assertEqual((code, seeing.values[url]), (0, "3.0.5, 2.26.12"))
        self.assertEqual(blind.values, {})

    def test_concurrent_overwrite_is_repaired(self):
        api = FakeGitHub()
        url = f"/repos/{HOME}/issues/101/issue-field-values"

        def overwrite(seconds):
            if seconds == ri.SETTLE_SECONDS:
                api.values[url] = "3.1.5"

        with mock.patch.object(ri.time, "sleep", side_effect=overwrite):
            code, _ = self.run_tool(api, "--write")
        self.assertEqual((code, api.values[url]), (0, "3.1.5, 3.0.5"))

    def test_public_release_never_names_private_issues(self):
        api = FakeGitHub()
        code, out = self.run_tool(api, "--write")
        self.assertEqual(code, 0)
        for text in (out, api.release_body, json.dumps(api.asset)):
            self.assertNotIn(PRIVATE, text)
        self.assertIn("1 issues in private repositories", out)
        # It is still updated.
        self.assertEqual(api.values[f"/repos/{PRIVATE}/issues/7/issue-field-values"], "3.0.5")

    def test_write_is_idempotent(self):
        api = FakeGitHub()
        self.run_tool(api, "--write")
        self.assertIn("* #101 via #10", api.release_body)
        body, values, comments = api.release_body, dict(api.values), json.dumps(api.comments)
        self.run_tool(api, "--write")
        self.assertEqual((api.release_body, api.values, json.dumps(api.comments)), (body, values, comments))

    def test_failure_is_reported_and_release_still_marked(self):
        api = FakeGitHub()
        api.fail_issue = 101
        code, out = self.run_tool(api, "--write")
        self.assertEqual(code, 1)
        self.assertIn("FAILED", out)
        self.assertIn(ri.START_MARKER, api.release_body)
        self.assertEqual(api.values[f"/repos/{HOME}/issues/102/issue-field-values"], "3.0.5")

    def test_private_release_stays_off_public_issues(self):
        api = FakeGitHub(visibility="private", field_visibility="ALL")
        self.run_tool(api, "--write")
        self.assertNotIn(f"/repos/{HOME}/issues/101/comments", api.comments)
        self.assertNotIn(f"/repos/{HOME}/issues/101/issue-field-values", api.values)
        self.assertIn(f"/repos/{PRIVATE}/issues/7/comments", api.comments)

        restricted = FakeGitHub(visibility="private")
        self.run_tool(restricted, "--write")
        self.assertEqual(restricted.values[f"/repos/{HOME}/issues/101/issue-field-values"], "3.0.5")
        self.assertNotIn(f"/repos/{HOME}/issues/101/comments", restricted.comments)

    def test_no_comment(self):
        api = FakeGitHub()
        self.run_tool(api, "--write", "--no-comment")
        self.assertEqual(api.comments, {})

    def test_saas_tag_is_skipped(self):
        api = FakeGitHub()
        args = ri.parse_args(["--repo", HOME, "--tag", "3.0.5-saas.2", "--write"])
        with contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(ri.run(args, [api]), 0)
        self.assertEqual(api.writes, [])


if __name__ == "__main__":
    unittest.main()
