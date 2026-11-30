# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

import unittest
from unittest.mock import patch
import json
from pathlib import Path
import sys
import tempfile

import remediate as r
import test_remediate as fixtures


class LinkGitHub(r.GitHub):
    def __init__(self):
        super().__init__("<test-token>")
        self.links = set()
        self.calls = []
        self.approved = False
        self.open = True
        self.readable = True
        self.apply_mutation = True
        self.mutation_error = False
        self.prs = []
        self.comments = []

    def pages(self, path):
        return self.comments if path.endswith("/comments") else self.prs

    def request(self, method, path, data=None):
        self.calls.append((method, path, data))
        if method == "GET" and path == "repos/example/repo":
            return {"default_branch": "main"}
        if method == "POST" and path.endswith("/comments"):
            self.comments.append({"id": 1, "body": data["body"]})
            return {}
        if method == "PATCH" and path == "repos/example/repo/pulls/1":
            return data
        if path == "repos/example/tracker/issues/7":
            return {"node_id": "example-issue", "state": "open" if self.open else "closed",
                    "labels": [{"name": "issue/approved"}] if self.approved else []}
        if path != "graphql":
            raise AssertionError((method, path))
        if "mutation LinkRemediationIssue" in data["query"]:
            if self.mutation_error:
                return {"errors": [{"message": "A private issue identifier must not appear in diagnostics"}]}
            self.assert_link_variables(data["variables"])
            if self.apply_mutation:
                self.links.add("example-issue")
            return {"data": {"addCloseIssueReferences": {"issue": {"id": "example-issue"}}}}
        if not self.readable:
            return {"data": {"node": None}}
        offset = int(data["variables"]["cursor"] or 0)
        entries = sorted(self.links)[offset:offset + 100]
        return {"data": {"node": {"closingIssuesReferences": {
            "nodes": [{"id": value} for value in entries],
            "pageInfo": {"hasNextPage": len(self.links) > offset + 100, "endCursor": str(offset + 100)},
        }}}}

    @staticmethod
    def assert_link_variables(variables):
        if variables != {"issueId": "example-issue", "pullRequestIds": ["example-pr"]}:
            raise AssertionError(variables)


class IssueLinkingTests(unittest.TestCase):
    def setUp(self):
        self.client = LinkGitHub()
        self.pr = {"number": 1, "node_id": "example-pr", "html_url": "https://github.com/example/repo/pull/1"}

    def link(self):
        return r.ensure_issue_link(self.client, "example/repo", self.pr, "example/tracker", 7)

    def mutations(self):
        return [call for call in self.client.calls if call[1] == "graphql" and "mutation " in call[2]["query"]]

    def test_links_private_issue_without_changing_public_pr_body_or_approving_issue(self):
        result = self.link()
        self.assertEqual(result["status"], "verified")
        self.assertTrue(result["approval_required"])
        self.assertEqual(self.client.links, {"example-issue"})
        self.assertEqual(len(self.mutations()), 1)
        self.assertTrue(all(path == "graphql" or method == "GET" for method, path, _ in self.client.calls))

    def test_repeated_link_is_verified_without_duplicate_mutation(self):
        self.link()
        self.link()
        self.assertEqual(len(self.mutations()), 1)

    def test_refreshes_validation_after_linking_without_exposing_private_issue_or_losing_notes(self):
        self.pr["body"] = "Human review notes."
        link = self.link()
        r.refresh_issue_check(self.client, "example/repo", self.pr, link)
        writes = [data for method, path, data in self.client.calls if method == "PATCH"]
        self.assertEqual(len(writes), 1)
        self.assertIn("Human review notes.", writes[0]["body"])
        self.assertIn("nspect-issue-link-verified:", writes[0]["body"])
        self.assertNotIn("example/tracker", writes[0]["body"])
        self.assertNotIn("example-issue", writes[0]["body"])
        r.refresh_issue_check(self.client, "example/repo", self.pr, self.link())
        self.assertEqual(len([call for call in self.client.calls if call[0] == "PATCH"]), 1)

    def test_repaired_link_refreshes_validation_again(self):
        r.refresh_issue_check(self.client, "example/repo", self.pr, self.link())
        self.client.links.clear()
        r.refresh_issue_check(self.client, "example/repo", self.pr, self.link())
        self.assertEqual(len([call for call in self.client.calls if call[0] == "PATCH"]), 2)

    def test_later_maintainer_approval_refreshes_validation_without_changing_issue_labels(self):
        r.refresh_issue_check(self.client, "example/repo", self.pr, self.link())
        self.client.approved = True
        r.refresh_issue_check(self.client, "example/repo", self.pr, self.link())
        r.refresh_issue_check(self.client, "example/repo", self.pr, self.link())
        self.assertEqual(len([call for call in self.client.calls if call[0] == "PATCH"]), 2)
        self.assertEqual(len(self.mutations()), 1)
        self.assertIn("nspect-issue-link-verified: approved:", self.pr["body"])
        self.assertFalse(any("/labels" in path for _, path, _ in self.client.calls))

    def test_reports_existing_maintainer_approval(self):
        self.client.approved = True
        self.assertFalse(self.link()["approval_required"])

    def test_refuses_to_silently_link_a_second_issue(self):
        self.client.links.add("another-issue")
        with self.assertRaisesRegex(RuntimeError, "another issue"):
            self.link()
        self.assertEqual(self.mutations(), [])

    def test_checks_all_pages_of_existing_links(self):
        self.client.links = {"example-issue"} | {f"other-{i:03}" for i in range(110)}
        with self.assertRaisesRegex(RuntimeError, "another issue"):
            self.link()
        reads = [call for call in self.client.calls if call[1] == "graphql"]
        self.assertEqual(len(reads), 2)
        self.assertEqual(self.mutations(), [])

    def test_closed_issue_is_not_linked(self):
        self.client.open = False
        with self.assertRaisesRegex(RuntimeError, "must be open"):
            self.link()
        self.assertEqual(self.mutations(), [])

    def test_unreadable_link_state_is_not_treated_as_success(self):
        self.client.readable = False
        with self.assertRaisesRegex(RuntimeError, "Cannot verify"):
            self.link()
        self.assertEqual(self.mutations(), [])

    def test_graphql_errors_do_not_expose_private_error_text(self):
        self.client.mutation_error = True
        with self.assertRaisesRegex(RuntimeError, "issue-link API failed") as context:
            self.link()
        self.assertNotIn("private issue identifier", str(context.exception))

    def test_successful_mutation_response_still_requires_read_back_verification(self):
        self.client.apply_mutation = False
        with patch.object(r.time, "sleep"), self.assertRaisesRegex(RuntimeError, "did not confirm"):
            self.link()
        self.assertEqual(len(self.mutations()), 1)


class AgentLinkingFlowTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix="nspect-link-flow-")
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        r.checked(["git", "init", "--quiet", "-b", "main"], self.root)
        r.checked(["git", "-c", "user.name=Example", "-c", "user.email=example@example.test",
                   "commit", "--quiet", "--allow-empty", "-m", "Fixture"], self.root)
        self.input = self.root / "issue.json"
        self.input.write_text(json.dumps(fixtures.issue()))
        self.output = self.root / "result.json"
        self.client = LinkGitHub()
        self.pr = {"node_id": "example-pr", "number": 1, "html_url": "https://github.com/example/repo/pull/1"}
        self.args = ["remediate.py", "--root", str(self.root), "--repository", "example/repo",
                     "--tracker", "example/tracker", "--issue-file", str(self.input), "--issue", "7",
                     "--apply", "--publish", "--output", str(self.output)]

    def test_unchanged_pr_repairs_missing_link_without_rebuilding_or_republishing(self):
        base = r.checked(["git", "rev-parse", "HEAD"], self.root).strip()
        self.client.prs = [{**self.pr, "body": r.state_marker(r.parse_issue(fixtures.issue()), base)}]
        with patch.object(r, "GitHub", return_value=self.client), patch.object(sys, "argv", self.args), \
                patch.object(r, "execute", side_effect=AssertionError("Must not rebuild")), \
                patch.object(r, "publish", side_effect=AssertionError("Must not republish")):
            r.main()
        result = json.loads(self.output.read_text())[0]
        self.assertEqual(result["status"], "unchanged")
        self.assertEqual(result["issue_link"]["status"], "verified")
        self.assertEqual(self.client.links, {"example-issue"})

    def test_new_pr_is_linked_and_missing_approval_is_reported_without_adding_a_label(self):
        modules = {"module": r.Module("module", status="updated", reason="Build passed")}
        with patch.object(r, "GitHub", return_value=self.client), patch.object(sys, "argv", self.args), \
                patch.object(r, "discover", return_value=modules), patch.object(r, "execute"), \
                patch.object(r, "publish", return_value=self.pr):
            r.main()
        result = json.loads(self.output.read_text())[0]
        self.assertEqual(result["status"], "pending-approval")
        self.assertEqual(result["url"], self.pr["html_url"])
        self.assertEqual(result["issue_link"]["status"], "verified")
        self.assertIn("maintainer must add issue/approved", self.client.comments[0]["body"])
        self.assertFalse(any("/labels" in path for _, path, _ in self.client.calls))

    def test_failed_link_verification_preserves_created_pr_and_fails_the_run(self):
        self.client.mutation_error = True
        modules = {"module": r.Module("module", status="updated", reason="Build passed")}
        with patch.object(r, "GitHub", return_value=self.client), patch.object(sys, "argv", self.args), \
                patch.object(r, "discover", return_value=modules), patch.object(r, "execute"), \
                patch.object(r, "publish", return_value=self.pr):
            with self.assertRaisesRegex(RuntimeError, "issue-link API failed"):
                r.main()
        result = json.loads(self.output.read_text())[0]
        self.assertEqual(result["status"], "linking-failed")
        self.assertEqual(result["url"], self.pr["html_url"])
        self.assertIn("issue linking failed", self.client.comments[0]["body"])


if __name__ == "__main__":
    unittest.main()
