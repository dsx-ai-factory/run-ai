<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# Versioned Docs

One Fern build of `main` publishes every supported version. **Every public
version is built from its release branch, including the newest one.** `main`'s
own docs are the next, unreleased version: they are never published under a
version label.

| Version | Nav file in `fern/docs.yml` | Content comes from |
|---|---|---|
| Released and supported (newest first) | `versions/v<X.Y>/fern/products/<product>.yml` | tip of `release-<X.Y>` |
| Next, unreleased (`hidden: true`, slug `next`) | `products/<product>.yml` | `main` |
| End of life | `archived-versions.yml` + redirect | externally hosted docs |

The first entry under `versions:` is the default version.

`fern/versions/` is generated and gitignored.
`tools/materialize-fern-versions.sh` reads which versions `docs.yml` registers
and fills `fern/versions/v<X.Y>/` from each `release-<X.Y>` branch, mirroring
the repo layout so the branch's `../../docs/...` nav paths resolve unchanged.
Nothing is synced back to `main`: every build reads the branch tip, so a docs
fix merged to `release-<X.Y>` is live on the next publish of `main`.

Write `path:` values unquoted: the script only recognizes
`path: versions/v<X.Y>/...`.

## Where a Docs Change Goes

| Change | Merge to | Goes live |
|---|---|---|
| Fix or addition for released `<X.Y>` | `release-<X.Y>` (and forward to `main`) | next publish of `main` |
| Docs for the next release | `main` | listed at GA, when its version is registered; reachable earlier only by direct `next` URL |

A docs PR to `main` is previewed under the hidden `next` version
(`/<product>/next/...`). Every publish also publishes `next`: it is hidden
from the version switcher, search and indexing, but a direct URL to it
resolves on the published site. So `main`'s unreleased docs are not private
before GA, only unlisted. If they must not be reachable at all, remove the
`next` entries from `docs.yml` and add them in the preview lane only.

## Where It Runs

- `fern-docs-ci.yaml`, before the nav check and `fern check`. It also runs on
  docs pushes to `release-*.*`, validating `main` against the new branch tip.
- The `run-ai/saas-configuration` preview and publish lanes, before
  `fern generate`. Publishing is manual: run **Publish Fern Docs (trigger)**
  (`publish-fern-docs.yaml`) with `ref: main`. Release tags do not publish
  self-hosted docs.
- Locally, before `fern check` or `fern docs dev`:

  ```bash
  tools/materialize-fern-versions.sh --fetch
  python3 ./tools/check-fern-nav.py fern
  ```

## New Release: When `<X.Y>` Reaches GA

`release-<X.Y>` is cut from `main` before GA. Every publish of `main` publishes
every version `docs.yml` registers, so `v<X.Y>` is registered at GA, not at the
cut: before GA it must not appear as a version, in the switcher, search or
indexing. Before GA, `next` shows `main`, not `release-<X.Y>`: the two drift
apart after the cut. To review the release's own docs, use the `v<X.Y>` entry
in the PR preview (step 2).

1. In `fern/docs.yml`, for **each** product (`self-hosted`, `multi-tenant`),
   add a `v<X.Y>` entry at the top of `versions:`. Nothing else changes: the
   previous version already reads from its own release branch.

   ```yaml
   versions:
     - display-name: "v<X.Y>"
       slug: v<X.Y>
       path: versions/v<X.Y>/fern/products/self-hosted.yml
     - display-name: "v<X.Y-1>"
       ...
   ```

2. Verify locally:

   ```bash
   tools/materialize-fern-versions.sh --fetch
   python3 ./tools/check-fern-nav.py fern
   (cd fern && fern check && fern docs dev)
   ```

   In the preview, open a page under `/<product>/v<X.Y>/` and confirm its links
   stay under `/<product>/v<X.Y>/`.

3. Merge at GA, then run **Publish Fern Docs (trigger)** with `ref: main`.

4. Make sure `release-<X.Y>` carries `tools/materialize-fern-versions.sh`,
   `tools/check-fern-nav.py`, and the current `fern-docs-ci.yaml`. A `push`
   workflow runs from the pushed branch's copy, so without them, docs pushes
   to `release-<X.Y>` are not validated against `main`. Branches cut from `main`
   after these files landed already have them.

## End of Life

For a version whose docs are hosted outside this site (`v2.2x`): point its
`docs.yml` entries at `archived-versions.yml` and add redirects for
`/<product>/v<X.Y>/:slug*`, as the `v2.2x` entries do. The script stops
materializing it automatically.

Versions built here (`v3.0` and later) have no external copy to redirect to.
Until a policy is agreed, keep the entry and add `availability: deprecated`,
which shows a warning banner on every page of that version.

## API Reference per Version

Each version's API reference is built from its own release branch. For every
`fern/apis/<name>/` on `release-<X.Y>`, the script writes
`fern/apis/<name>-v<X-Y>/` (gitignored), pointing at the OpenAPI specs copied
from that branch into `fern/versions/v<X.Y>/control-plane/`, and repoints
`api-name: <name>` in that version's product files to `<name>-v<X-Y>`. A
release branch without `fern/apis/` falls back to the specs on `main`.
