#!/usr/bin/env python3

# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

"""Record which issues a release contains, and which releases fixed an issue.

Run once per release, after the release's pipeline has passed:

  1. start tag   newest older release of the same X.Y line already processed
  2. commits     everything in start..tag
  3. commit -> PR, following backports to the original PR
  4. PR -> issues, from the "Development" links of both PRs
  5. write       "Fixed in" field and comment on each issue, issues.json and an
                 "Issues" section on the release

Nothing is written without --write. Re-running a tag gives the same result.

Issues can live in private repositories. They are updated, but never named in
the notes or assets of a public release, nor in the log unless --show-private
is given. Set --show-private only where the log itself is private.

Tokens are read from GITHUB_TOKEN, GH_TOKEN and GIT_HUB_OSS. GitHub silently
hides links to issues a token cannot see, so links are read with every token
and the results are merged.
"""

from __future__ import annotations

import argparse
import json
import os
import re
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
from concurrent.futures import ThreadPoolExecutor
from dataclasses import dataclass, field
from pathlib import Path

API = "https://api.github.com"
UPLOADS = "https://uploads.github.com"
TOKEN_VARS = ("GITHUB_TOKEN", "GH_TOKEN", "GIT_HUB_OSS")
START_MARKER = "<!-- release-issues:start -->"
RANGE_RE = re.compile(r"<!-- release-issues:from (\S+) -->")
END_MARKER = "<!-- release-issues:end -->"
ASSET_NAME = "issues.json"
# GitHub rejects release notes longer than this.
MAX_BODY = 125_000
# A backport of a backport: v2.x PR -> release-3.0 PR -> main PR.
MAX_BACKPORT_DEPTH = 3
BATCH = 25
SETTLE_SECONDS = 15

VERSION_RE = re.compile(r"^(\d+)\.(\d+)\.(\d+)(?:[-.+]?(.+))?$")
REF = (
    r"(?:https://(?:api\.)?github\.com/(?:repos/)?(?P<url_repo>[\w.-]+/[\w.-]+)/pulls?/(?P<url_num>\d+)"
    r"|(?:(?P<repo>[\w.-]+/[\w.-]+)|(?<![\w/&]))#(?P<num>\d+)\b)"
)
REF_RE = re.compile(REF)
BACKPORT_RE = re.compile(r"\b(?:back-?port(?:s|ed|ing)?|cherry[- ]pick(?:s|ed)?)\b", re.I)
LIST_SEPARATOR_RE = re.compile(r"^[\s,&+]*(?:and)?[\s,&+]*$")
NEGATED_RE = re.compile(r"\bnot\s+(?:an?\s+)?$", re.I)
CLOSING_RE = re.compile(
    r"\b(?:close[sd]?|fix(?:e[sd])?|resolve[sd]?):?\s+"
    # In a Markdown link the target counts, not the text.
    r"(?:\[[^\]\n]*\]\()?"
    r"(?:https://github\.com/(?P<url_repo>[\w.-]+/[\w.-]+)/issues/(?P<url_num>\d+)"
    r"|(?P<repo>[\w.-]+/[\w.-]+)?#(?P<num>\d+)\b)",
    re.I,
)
CHERRY_PICK_RE = re.compile(r"cherry picked from commit ([0-9a-f]{40})")
SUBJECT_PR_RE = re.compile(r"\(#(\d+)\)")
TRAILING_PR_RE = re.compile(r"\(#(\d+)\)\s*$")
REVERT_RE = re.compile(r"^(?:\s*\[[^\]]*\])*\s*revert\b", re.I)


class ApiError(Exception):
    def __init__(self, status: int, message: str):
        super().__init__(f"HTTP {status}: {message}")
        self.status = status


class Client:
    """Minimal GitHub client bound to one token."""

    def __init__(self, token: str, name: str):
        self.token = token
        self.name = name

    def request(self, method: str, url: str, body=None, content_type: str = "application/json"):
        if not url.startswith("https://"):
            url = API + url
        data = body if body is None or isinstance(body, bytes) else json.dumps(body).encode()
        for attempt in range(5):
            req = urllib.request.Request(
                url,
                data=data,
                method=method,
                headers={
                    "Authorization": f"Bearer {self.token}",
                    "Accept": "application/vnd.github+json",
                    "X-GitHub-Api-Version": "2026-03-10",
                    "User-Agent": "release-issues",
                    "Content-Type": content_type,
                },
            )
            try:
                with urllib.request.urlopen(req, timeout=60) as response:
                    raw = response.read()
                    return json.loads(raw) if raw else None
            except urllib.error.HTTPError as error:
                text = error.read().decode(errors="replace")
                limited = error.code == 429 or (error.code == 403 and "rate limit" in text.lower())
                # A write that failed with 5xx may still have been applied.
                safe = method == "GET" or url.endswith("/graphql")
                if attempt < 4 and (limited or (error.code >= 500 and safe)):
                    time.sleep(int(error.headers.get("Retry-After") or (60 if limited else 2**attempt)))
                    continue
                try:
                    text = json.loads(text).get("message", "")
                except ValueError:
                    text = ""
                raise ApiError(error.code, text[:200]) from None
            except (urllib.error.URLError, TimeoutError) as error:
                if attempt < 4 and method == "GET":
                    time.sleep(2**attempt)
                    continue
                raise ApiError(0, type(error).__name__) from None
        raise ApiError(0, "retries exhausted")

    def paginate(self, path: str):
        sep = "&" if "?" in path else "?"
        page = 1
        while True:
            items = self.request("GET", f"{path}{sep}per_page=100&page={page}")
            yield from items
            if len(items) < 100:
                return
            page += 1

    def graphql(self, query: str, variables: dict | None = None) -> dict:
        """Return `data`; fields the token cannot see come back as null."""
        result = self.request("POST", "/graphql", {"query": query, "variables": variables or {}})
        if not result.get("data"):
            errors = "; ".join(e.get("type") or "error" for e in result.get("errors", []))
            raise ApiError(200, f"GraphQL: {errors}")
        return result["data"]


# --- versions ---------------------------------------------------------------


@dataclass(frozen=True)
class Version:
    line: tuple[int, int]
    patch: int
    suffix: str

    @property
    def key(self):
        # A pre-release sorts before the release itself; digits compare as numbers.
        parts = tuple((0, int(p), "") if p.isdigit() else (1, 0, p) for p in re.findall(r"\d+|\D+", self.suffix))
        return (*self.line, self.patch, not self.suffix, parts)


def parse_version(tag: str, prefix: str = "") -> Version | None:
    if not tag.startswith(prefix):
        return None
    match = VERSION_RE.match(tag[len(prefix) :])
    if not match:
        return None
    return Version((int(match[1]), int(match[2])), int(match[3]), match[4] or "")


def is_saas(tag: str) -> bool:
    return "-saas." in tag


def merge_fixed_in(current: str, tag: str, prefix: str = "") -> str:
    """Keep one tag per X.Y line, the newest, ordered from the newest line down."""
    new = parse_version(tag, prefix)
    if new is None:
        raise ValueError(f"cannot parse tag {tag!r}")
    best = {new.line: (new, tag)}
    unknown = []
    for entry in filter(None, (e.strip() for e in (current or "").split(","))):
        version = parse_version(entry, prefix)
        if version is None:
            # Not ours to interpret: someone typed it, so keep it.
            unknown.append(entry)
        elif version.line not in best or version.key > best[version.line][0].key:
            best[version.line] = (version, entry)
    ordered = [text for _, text in sorted(best.values(), key=lambda v: v[0].key, reverse=True)]
    return ", ".join(ordered + unknown)


def pick_start(tag: str, releases: list[dict], prefix: str = "", *, preview: bool = False) -> tuple[str | None, str]:
    """Return (start tag, reason). The start is None when it must be given by hand."""
    version = parse_version(tag, prefix)
    for release in releases:
        # A re-run repairs the same range, even if an older release was processed since.
        recorded = RANGE_RE.search(release.get("body") or "") if release["tag_name"] == tag else None
        if recorded:
            return recorded[1], "recorded by the previous run"
    older = []
    for release in releases:
        name = release["tag_name"]
        candidate = parse_version(name, prefix)
        if candidate and not release.get("draft") and not is_saas(name) and candidate.key < version.key:
            older.append((candidate, name, START_MARKER in (release.get("body") or "")))
    older.sort(key=lambda c: c[0].key, reverse=True)
    same_line = [c for c in older if c[0].line == version.line]
    for _, name, processed in same_line:
        if processed:
            return name, "newest processed release of this line"
    if same_line and preview:
        return same_line[0][1], "newest earlier release; none is processed yet"
    if same_line:
        return None, "no earlier release of this line has been processed"
    if older:
        previous = older[0][0].line
        first = [c for c in older if c[0].line == previous][-1]
        return first[1], "first release of the previous line"
    return None, "there is no earlier release"


# --- backport references ----------------------------------------------------


def parse_refs(text: str, repo: str) -> set[tuple[str, int]]:
    """PRs named right after a backport or cherry-pick keyword, on the same line."""
    found = set()
    for line in (text or "").splitlines():
        for keyword in BACKPORT_RE.finditer(line):
            if NEGATED_RE.search(line[: keyword.start()]):
                continue
            rest = line[keyword.end() :]
            position = None
            for ref in REF_RE.finditer(rest):
                # Only the first reference and a list that directly continues it
                # ("#1, #2 and #3"); later ones on the line are other context.
                if position is None:
                    if ref.start() > 120:
                        break
                elif not LIST_SEPARATOR_RE.match(rest[position : ref.start()]):
                    break
                position = ref.end()
                found.add((ref["url_repo"] or ref["repo"] or repo, int(ref["url_num"] or ref["num"])))
    return found


def parse_closing(text: str, repo: str) -> set[tuple[str, int]]:
    """Issues named with a closing keyword.

    GitHub turns these into links only for PRs into the default branch, so on a
    release branch the text is all there is.
    """
    return {
        (m["url_repo"] or m["repo"] or repo, int(m["url_num"] or m["num"])) for m in CLOSING_RE.finditer(text or "")
    }


# --- resolving --------------------------------------------------------------


@dataclass
class Issue:
    repo: str
    number: int
    public: bool
    prs: set[tuple[str, int]] = field(default_factory=set)

    @property
    def ref(self) -> str:
        return f"{self.repo}#{self.number}"


@dataclass
class Result:
    issues: dict[str, Issue]
    commits: int
    prs: int
    exempt: list[int]
    unresolved_prs: list[int]
    unresolved_commits: list[str]


PR_FIELDS = """
  number title body
  repository { nameWithOwner }
  author { __typename login }
  closingIssuesReferences(first: 50) { nodes { number repository { nameWithOwner visibility } } }
"""


def add_issue(pr: dict, issue: dict) -> None:
    repo, number = issue["repository"]["nameWithOwner"], issue["number"]
    pr["issues"][f"{repo}#{number}"] = (repo, number, issue["repository"].get("visibility") == "PUBLIC")


def numbered(keys: list[tuple[str, int]], kind: str, fields: str) -> str:
    """One query for many PRs or issues, aliased n0, n1, ..."""
    parts = " ".join(
        f"n{i}: repository(owner: {json.dumps(r.split('/')[0])}, name: {json.dumps(r.split('/')[1])}) "
        f"{{ {kind}(number: {n}) {{ {fields} }} }}"
        for i, (r, n) in enumerate(keys)
    )
    return f"{{ {parts} }}"


class Resolver:
    def __init__(self, clients: list[Client], repo: str, original_repos: list[str], exempt_authors: list[str]):
        self.clients = clients
        self.repo = repo
        # PR text can be written by anyone, so only follow it to known repositories.
        self.trusted = {r.lower() for r in [repo, *original_repos]}
        self.trusted_owners = {r.split("/")[0] for r in self.trusted}
        self.exempt_authors = {a.lower() for a in exempt_authors}
        self.prs: dict[tuple[str, int], dict | None] = {}

    def _query_all(self, query: str, variables: dict) -> list[dict]:
        results, last = [], None
        for client in self.clients:
            try:
                results.append(client.graphql(query, variables))
            except ApiError as error:
                last = error
        if not results:
            raise last or ApiError(0, "no token available")
        return results

    def _merge(self, node: dict) -> tuple[str, int]:
        key = (node["repository"]["nameWithOwner"], node["number"])
        known = self.prs.get(key)
        if not known:
            self.prs[key] = known = {**node, "issues": {}}
        for issue in node["closingIssuesReferences"]["nodes"] or []:
            if issue:
                add_issue(known, issue)
        return key

    def commits(self, start: str, tag: str) -> list[dict]:
        base = f"/repos/{self.repo}/compare/{urllib.parse.quote(start)}...{urllib.parse.quote(tag)}"
        commits, page = [], 1
        while True:
            data = first_success(self.clients, lambda c, p=page: c.request("GET", f"{base}?per_page=100&page={p}"))
            commits += data["commits"]
            if not data["commits"] or len(commits) >= data["total_commits"]:
                break
            page += 1
        if len(commits) != data["total_commits"]:
            raise SystemExit(f"error: read {len(commits)} of {data['total_commits']} commits")
        return commits

    def commit_prs(self, shas: list[str]) -> dict[str, set[tuple[str, int]]]:
        """Merged PRs of each commit. An open PR that merely contains it does not count."""
        owner, name = self.repo.split("/")
        found = {sha: {"exact": set(), "merged": set()} for sha in shas}

        def fetch(batch: list[str]) -> list[dict]:
            objects = " ".join(
                f'c{i}: object(oid: "{sha}") {{ ... on Commit {{ associatedPullRequests(first: 20) '
                "{ nodes { number merged repository { nameWithOwner } mergeCommit { oid } } } } }"
                for i, sha in enumerate(batch)
            )
            query = f"query($o: String!, $n: String!) {{ repository(owner: $o, name: $n) {{ {objects} }} }}"
            return self._query_all(query, {"o": owner, "n": name})

        for batch, results in in_batches(fetch, shas):
            for data in results:
                for i, sha in enumerate(batch):
                    commit = (data["repository"] or {}).get(f"c{i}") or {}
                    for node in (commit.get("associatedPullRequests") or {}).get("nodes") or []:
                        if node and node["merged"]:
                            exact = (node["mergeCommit"] or {}).get("oid") == sha
                            key = (node["repository"]["nameWithOwner"], node["number"])
                            found[sha]["exact" if exact else "merged"].add(key)
        return {sha: kinds["exact"] or kinds["merged"] for sha, kinds in found.items()}

    def load(self, keys: set[tuple[str, int]]) -> None:
        missing = sorted(k for k in keys if k not in self.prs)
        self.prs.update(dict.fromkeys(missing))
        loaded = []
        for batch, results in in_batches(lambda b: self._query_all(numbered(b, "pullRequest", PR_FIELDS), {}), missing):
            for data in results:
                for i, key in enumerate(batch):
                    node = (data.get(f"n{i}") or {}).get("pullRequest")
                    # A backport can ship before its original is merged.
                    if node:
                        actual = self._merge(node)
                        self.prs[key] = self.prs[actual]
                        loaded.append(key)
        self._add_closing(loaded)

    def _add_closing(self, keys: list[tuple[str, int]]) -> None:
        """Fall back to closing keywords for PRs that have no real link."""
        wanted: dict[tuple[str, int], list[dict]] = {}
        for key in dict.fromkeys(keys):
            pr = self.prs[key]
            if not pr["issues"]:
                for ref in parse_closing(pr["body"], key[0]):
                    if ref[0].split("/")[0].lower() in self.trusted_owners:
                        wanted.setdefault(ref, []).append(pr)
        fields = "number repository { nameWithOwner visibility }"
        for batch, results in in_batches(lambda b: self._query_all(numbered(b, "issue", fields), {}), sorted(wanted)):
            for data in results:
                for i, ref in enumerate(batch):
                    issue = (data.get(f"n{i}") or {}).get("issue")
                    if issue:
                        for pr in wanted[ref]:
                            add_issue(pr, issue)

    def _originals(self, repo: str, title: str, body: str) -> set[tuple[str, int]]:
        if REVERT_RE.match(title):
            # The PR named in a revert is the one being undone.
            return set()
        numbers = SUBJECT_PR_RE.findall(title)
        refs = parse_refs(title, repo) | parse_refs(body, repo) | {(repo, int(n)) for n in numbers}
        return {r for r in refs if r[0].lower() in self.trusted}

    def expand(self, start: set[tuple[str, int]]) -> set[tuple[str, int]]:
        """The given PRs plus every PR they are a backport of."""
        self.load(start)
        seen, frontier = set(start), set(start)
        for _ in range(MAX_BACKPORT_DEPTH):
            following = set()
            for key in frontier:
                pr = self.prs.get(key)
                if pr:
                    following |= self._originals(key[0], pr["title"], pr["body"])
            frontier = following - seen
            if not frontier:
                break
            self.load(frontier)
            seen |= frontier
        return seen

    def resolve(self, start: str, tag: str) -> Result:
        commits = self.commits(start, tag)
        messages = {c["sha"]: c["commit"]["message"] for c in commits}
        by_commit = self.commit_prs(list(messages))

        extra: dict[str, set[tuple[str, int]]] = {}
        picked: dict[str, str] = {}
        for sha, message in messages.items():
            subject = message.split("\n", 1)[0]
            reverts = bool(REVERT_RE.match(subject))
            numbers = [(self.repo, int(n)) for n in SUBJECT_PR_RE.findall(subject)]
            # A squash merge appends its own PR; earlier numbers are of other PRs.
            own_number = TRAILING_PR_RE.search(subject)
            if not by_commit[sha] and own_number:
                by_commit[sha] = {(self.repo, int(own_number[1]))}
            extra[sha] = set() if reverts else set(numbers)
            source = CHERRY_PICK_RE.search(message)
            if source and not reverts:
                picked[sha] = source[1]
        self.load({k for keys in [*by_commit.values(), *extra.values()] for k in keys})
        sources = self.commit_prs(sorted(set(picked.values()))) if picked else {}
        self.load({k for keys in sources.values() for k in keys})

        result = Result({}, len(commits), 0, [], [], [])
        merged: dict[tuple[str, int], set[tuple[str, int]]] = {}
        for sha in messages:
            own = {k for k in by_commit[sha] if self.prs.get(k)}
            origins = extra[sha] | sources.get(picked.get(sha, ""), set())
            if not own:
                own = {k for k in origins if self.prs.get(k)}
            if not own:
                result.unresolved_commits.append(sha)
            for key in own:
                merged.setdefault(key, set()).update(origins)

        result.prs = len(merged)
        for key, origins in sorted(merged.items()):
            issues = {}
            for related in self.expand({key} | origins):
                issues.update((self.prs.get(related) or {}).get("issues", {}))
            for ref, (repo, number, public) in issues.items():
                result.issues.setdefault(ref, Issue(repo, number, public)).prs.add(key)
            if not issues:
                (result.exempt if self._is_exempt(self.prs[key]) else result.unresolved_prs).append(key[1])
        return result

    def _is_exempt(self, pr: dict) -> bool:
        author = pr["author"] or {}
        return author.get("__typename") == "Bot" or author.get("login", "").lower() in self.exempt_authors


# --- output -----------------------------------------------------------------


def chunks(items: list, size: int = BATCH):
    return (items[i : i + size] for i in range(0, len(items), size))


def in_batches(fetch, items: list):
    """Yield (batch, fetch(batch)) in order, with a few requests in flight."""
    batches = list(chunks(items))
    with ThreadPoolExecutor(max_workers=4) as pool:
        yield from zip(batches, pool.map(fetch, batches), strict=True)


def first_success(clients: list[Client], action):
    last = ApiError(0, "no token available")
    for client in clients:
        try:
            return action(client)
        except ApiError as error:
            last = error
    raise last


def short_ref(repo: str, number: int, home: str) -> str:
    return f"#{number}" if repo.lower() == home.lower() else f"{repo}#{number}"


def visible_issues(issues: dict[str, Issue], release_is_public: bool) -> list[Issue]:
    shown = [i for i in issues.values() if i.public or not release_is_public]
    return sorted(shown, key=lambda i: (i.repo.lower(), i.number))


def render_section(issues: list[Issue], repo: str, start: str) -> str:
    lines = [START_MARKER, f"<!-- release-issues:from {start} -->", "## Issues", ""]
    if issues:
        for issue in issues:
            prs = ", ".join(short_ref(r, n, repo) for r, n in sorted(issue.prs))
            lines.append(f"* {short_ref(issue.repo, issue.number, repo)} via {prs}")
    else:
        lines.append("No linked issues to list for this release.")
    return "\n".join([*lines, END_MARKER])


def splice_section(body: str, section: str) -> str:
    """Replace the existing section, or append one. Falls back to a pointer, then to bare markers."""
    body = (body or "").replace("\r\n", "\n")
    start, end = body.find(START_MARKER), body.find(END_MARKER)
    if start != -1 and end > start:
        before, after = body[:start], body[end + len(END_MARKER) :]
    else:
        before, after = (body.rstrip() + "\n\n") if body.strip() else "", ""
    head = section.split("## Issues", 1)[0]
    pointer = f"{head}## Issues\n\nSee `{ASSET_NAME}` in the assets.\n{END_MARKER}"
    for candidate in (section, pointer, head + END_MARKER):
        if len(before + candidate + after) <= MAX_BODY:
            return before + candidate + after
    raise ApiError(0, "the release notes are too long to add the Issues section")


def comment_body(repo: str, tag: str, prs: set[tuple[str, int]]) -> str:
    links = ", ".join(f"{r}#{n}" for r, n in sorted(prs))
    url = f"https://github.com/{repo}/releases/tag/{urllib.parse.quote(tag)}"
    return f"<!-- release-issues:{repo}@{tag} -->\nFixed in [{tag}]({url}) via {links}"


class Writer:
    def __init__(self, clients: list[Client], repo: str, tag: str, prefix: str, public: bool, field_name: str):
        self.clients = clients
        self.repo = repo
        self.tag = tag
        self.prefix = prefix
        self.public = public
        self.field_name = field_name
        self.fields: dict[tuple[Client, str], dict | None] = {}

    def field_for(self, client: Client, repo: str) -> dict | None:
        # Read through the repository: the organization endpoint needs a permission
        # that a workflow's own token never has.
        # Per token: one that cannot see a restricted field would read its value as
        # empty and overwrite it, so such a token must not be used for the update.
        key = (client, repo)
        if key not in self.fields:
            owner, name = repo.split("/")
            data = client.graphql(
                """query($o: String!, $n: String!) { repository(owner: $o, name: $n) { issueFields(first: 100) {
                     nodes { ... on IssueFieldText { name fullDatabaseId visibility } } } } }""",
                {"o": owner, "n": name},
            )
            fields = (data["repository"] or {}).get("issueFields")
            if not fields:
                raise ApiError(404, "issue fields not visible")
            self.fields[key] = next(
                (f for f in fields["nodes"] if f and f.get("name", "").lower() == self.field_name.lower()), None
            )
        return self.fields[key]

    def check(self, issue: Issue) -> str:
        """Say whether a real run could update the issue, without changing it."""
        owner, name = issue.repo.split("/")
        writable = False
        for client in self.clients:
            try:
                data = client.graphql(
                    """query($o: String!, $n: String!, $i: Int!) { repository(owner: $o, name: $n) {
                         issue(number: $i) { viewerCanSetFields } } }""",
                    {"o": owner, "n": name, "i": issue.number},
                )
                found = (data["repository"] or {}).get("issue")
                if found and found["viewerCanSetFields"]:
                    writable = True
                    if self.field_for(client, issue.repo):
                        return "ready"
            except ApiError:
                continue
        if writable:
            return f"writable, but no {self.field_name!r} text field is visible"
        return "NOT WRITABLE by any token"

    def _leaks(self, issue: Issue) -> bool:
        """True for a public issue in a release whose repository is private."""
        return issue.public and not self.public

    def current_value(self, client: Client, issue: Issue) -> str:
        owner, name = issue.repo.split("/")
        data = client.graphql(
            """query($o: String!, $n: String!, $i: Int!) { repository(owner: $o, name: $n) { issue(number: $i) {
                 issueFieldValues(first: 50) { nodes { ... on IssueFieldTextValue {
                   value field { ... on IssueFieldText { name } } } } } } } }""",
            {"o": owner, "n": name, "i": issue.number},
        )
        found = (data["repository"] or {}).get("issue")
        if not found:
            raise ApiError(404, "issue not visible")
        for node in found["issueFieldValues"]["nodes"]:
            if node and (node.get("field") or {}).get("name", "").lower() == self.field_name.lower():
                return node["value"] or ""
        return ""

    def set_field(self, issue: Issue) -> str:
        """Update the field. Never returns its value: that may be restricted and this log public."""

        def write(client: Client) -> str:
            target = self.field_for(client, issue.repo)
            if target is None:
                raise ApiError(404, f"no text issue field named {self.field_name!r}")
            if self._leaks(issue) and target["visibility"] == "ALL":
                return "skipped: the field is public and this release is private"
            status = "unchanged"
            # Releases of two lines can finish together, and the API has no
            # compare-and-set, so read back and merge again if we were overwritten.
            for _ in range(3):
                current = self.current_value(client, issue)
                wanted = merge_fixed_in(current, self.tag, self.prefix)
                if current == wanted:
                    return status
                # POST changes only this field; PUT would clear the others.
                client.request(
                    "POST",
                    f"/repos/{issue.repo}/issues/{issue.number}/issue-field-values",
                    {"issue_field_values": [{"field_id": int(target["fullDatabaseId"]), "value": wanted}]},
                )
                status = "updated"
                time.sleep(1)
            if self.current_value(client, issue) != wanted:
                raise ApiError(0, "field value did not settle")
            return status

        return first_success(self.clients, write)

    def comment(self, issue: Issue) -> str:
        if self._leaks(issue):
            return "skipped: public issue, private release"
        body = comment_body(self.repo, self.tag, issue.prs)
        marker = body.split("\n", 1)[0]
        path = f"/repos/{issue.repo}/issues"

        def write(client: Client) -> str:
            for existing in client.paginate(f"{path}/{issue.number}/comments"):
                if (existing.get("body") or "").startswith(marker):
                    if existing["body"] == body:
                        return "unchanged"
                    client.request("PATCH", f"{path}/comments/{existing['id']}", {"body": body})
                    return "updated"
            client.request("POST", f"{path}/{issue.number}/comments", {"body": body})
            time.sleep(1)
            return "added"

        return first_success(self.clients, write)

    def release(self, issues: list[Issue], start: str) -> None:
        path = f"/repos/{self.repo}/releases"
        tag = urllib.parse.quote(self.tag, safe="")
        manifest = {
            "repository": self.repo,
            "tag": self.tag,
            "start_tag": start,
            "issues": [
                {"repository": i.repo, "number": i.number, "pull_requests": [f"{r}#{n}" for r, n in sorted(i.prs)]}
                for i in issues
            ],
        }

        def write(client: Client) -> None:
            release = client.request("GET", f"{path}/tags/{tag}")
            for asset in client.paginate(f"{path}/{release['id']}/assets"):
                if asset["name"] == ASSET_NAME:
                    client.request("DELETE", f"{path}/assets/{asset['id']}")
            client.request(
                "POST",
                f"{UPLOADS}{path}/{release['id']}/assets?name={ASSET_NAME}",
                (json.dumps(manifest, indent=2) + "\n").encode(),
            )
            # The section marks the release as processed, so it goes last.
            body = splice_section(release.get("body"), render_section(issues, self.repo, start))
            if body != release.get("body"):
                client.request("PATCH", f"{path}/{release['id']}", {"body": body})

        first_success(self.clients, write)


def summary(result: Result, args, start: str, reason: str, notes: dict[str, str], hidden: bool) -> str:
    """Markdown report. With hidden=True private issues are only counted."""
    shown = [i for i in result.issues.values() if i.public or not hidden]
    lines = [
        f"## {args.repo} {args.tag}" + ("" if args.write else " (dry run)"),
        "",
        f"Range `{start}..{args.tag}` ({reason}): {result.commits} commits, {result.prs} pull requests, "
        f"{len(result.issues)} issues.",
        "",
    ]
    if shown:
        lines += ["| Issue | Pull requests | Result |", "|---|---|---|"]
        for issue in sorted(shown, key=lambda i: (i.repo.lower(), i.number)):
            prs = ", ".join(f"{r}#{n}" for r, n in sorted(issue.prs))
            lines.append(f"| {issue.ref} | {prs} | {notes.get(issue.ref, '-')} |")
        lines.append("")
    if len(shown) < len(result.issues):
        lines += [f"{len(result.issues) - len(shown)} issues in private repositories are not listed here.", ""]
    if result.unresolved_prs:
        prs = ", ".join(f"{args.repo}#{n}" for n in result.unresolved_prs)
        lines += [f"**No visible linked issue ({len(result.unresolved_prs)}):** {prs}", ""]
    if result.unresolved_commits:
        lines += ["**No pull request:** " + ", ".join(s[:10] for s in result.unresolved_commits), ""]
    lines.append(f"{len(result.exempt)} dependency or bot pull requests have no issue, as expected.")
    return "\n".join(lines)


def parse_args(argv=None):
    parser = argparse.ArgumentParser(description=__doc__.split("\n", 1)[0])
    parser.add_argument("--repo", required=True, help="repository that made the release (owner/name)")
    parser.add_argument("--tag", required=True)
    parser.add_argument("--start-tag", default="", help="override the detected starting tag")
    parser.add_argument("--tag-prefix", default="", help='for example "v" for v1.2.3')
    parser.add_argument("--original-repos", default="", help="other repositories backports may point to")
    parser.add_argument("--exempt-authors", default="", help="accounts whose PRs need no issue; bots always are")
    parser.add_argument("--field-name", default="Fixed in")
    parser.add_argument("--no-comment", action="store_true", help="do not comment on issues, e.g. for a backfill")
    parser.add_argument("--show-private", action="store_true", help="name private issues in the log")
    parser.add_argument("--write", action="store_true", help="write the results; without it nothing changes")
    return parser.parse_args(argv)


def run(args, clients: list[Client]) -> int:
    if is_saas(args.tag):
        print(f"{args.tag} is a SaaS tag; nothing to do.")
        return 0
    if parse_version(args.tag, args.tag_prefix) is None:
        raise SystemExit(f"error: {args.tag!r} is not {args.tag_prefix}X.Y.Z")

    info = first_success(clients, lambda c: c.request("GET", f"/repos/{args.repo}"))
    release_is_public = info.get("visibility") == "public"
    releases = first_success(clients, lambda c: list(c.paginate(f"/repos/{args.repo}/releases")))
    if args.tag not in {r["tag_name"] for r in releases}:
        raise SystemExit(f"error: no release found for tag {args.tag}")

    if args.start_tag:
        start, reason = args.start_tag, "given"
    else:
        start, reason = pick_start(args.tag, releases, args.tag_prefix, preview=not args.write)
        if start is None:
            raise SystemExit(f"error: {reason}; pass --start-tag")

    resolver = Resolver(clients, args.repo, args.original_repos.split(), args.exempt_authors.split())
    result = resolver.resolve(start, args.tag)

    notes: dict[str, str] = {}
    failed = 0
    writer = Writer(clients, args.repo, args.tag, args.tag_prefix, release_is_public, args.field_name)
    if not args.write:
        # Access is per repository, so one issue of each is enough.
        checks: dict[str, str] = {}
        for issue in result.issues.values():
            if issue.repo not in checks:
                checks[issue.repo] = writer.check(issue)
        notes = {ref: checks[issue.repo] for ref, issue in result.issues.items()}
    else:
        for ref, issue in sorted(result.issues.items()):
            steps = [("field", writer.set_field)]
            if not args.no_comment:
                steps.append(("comment", writer.comment))
            outcome = []
            for name, step in steps:
                try:
                    outcome.append(f"{name}: {step(issue)}")
                except ApiError as error:
                    failed += 1
                    outcome.append(f"{name}: FAILED ({error})")
            notes[ref] = "; ".join(outcome)
        # Another line's release may have overwritten a field with a value it read
        # before our write, so look once more after the last one has settled.
        if result.issues:
            time.sleep(SETTLE_SECONDS)
        for ref, issue in result.issues.items():
            if "FAILED" not in notes[ref]:
                try:
                    if writer.set_field(issue) == "updated":
                        notes[ref] += "; field restored after a concurrent update"
                except ApiError as error:
                    failed += 1
                    notes[ref] += f"; re-check FAILED ({error})"
        # Written even if an issue failed: the job fails and can be re-run, while
        # an unmarked release would credit its issues to the next tag.
        try:
            writer.release(visible_issues(result.issues, release_is_public), start)
        except ApiError as error:
            failed += 1
            print(f"::error::Could not update the release: {error}")

    report = summary(result, args, start, reason, notes, hidden=not args.show_private)
    print(report)
    if path := os.environ.get("GITHUB_STEP_SUMMARY"):
        with Path(path).open("a", encoding="utf-8") as handle:
            handle.write(report + "\n")
    if failed:
        print(f"::error::{failed} updates failed; re-run this job after fixing the cause.")
    return 1 if failed else 0


def main() -> int:
    args = parse_args()
    clients, seen = [], set()
    for name in TOKEN_VARS:
        token = os.environ.get(name, "").strip()
        if token and token not in seen:
            seen.add(token)
            clients.append(Client(token, name))
    if not clients:
        raise SystemExit(f"error: set one of {', '.join(TOKEN_VARS)}")
    try:
        return run(args, clients)
    except ApiError as error:
        raise SystemExit(f"error: {error}") from None


if __name__ == "__main__":
    sys.exit(main())
