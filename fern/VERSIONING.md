<!--
SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
SPDX-License-Identifier: Apache-2.0
-->

# Versioned Docs

One Fern publish of `main` builds the whole site. `main`'s `fern/docs.yml`
holds the **list of versions**. Every released version is built **from its
release branch** with Fern's `ref:` option: its pages, navigation and API
Reference all come from `release-<X.Y>`. `main`'s own docs are the next,
unreleased version and are not published.

| Version | Entry in `fern/docs.yml` | Content comes from |
|---|---|---|
| Released and supported (newest first) | `ref: release-<X.Y>` | tip of `release-<X.Y>` |
| End of life | `path: archived-versions.yml` + redirect | externally hosted docs |

The first entry under `versions:` is the default version: it is served at the
unversioned URLs and used for the sitemap, search and `llms.txt`.

See [Fern: build a version from a git ref](https://buildwithfern.com/learn/docs/configuration/versions#build-a-version-from-a-git-ref).
Theme and the version list come from the ref being published (`main`); a
ref-backed version's pages, navigation, assets and API Reference come from its
ref. Fern builds the ref's **default version**: the first entry of that
branch's own `docs.yml`, which must be the branch's own `products/<product>.yml`
(see [New Release](#new-release-when-xy-reaches-ga)).

Requires Fern CLI 5.91.0 or later; the `nvidia` org requires 5.168.0 or later.
The version in `fern/fern.config.json` must match `FERN_CLI_VERSION` in the
`run-ai/saas-configuration` preview and publish workflows.

## Where a Docs Change Goes

| Change | Merge to | Goes live |
|---|---|---|
| Fix or addition for released `<X.Y>` | `release-<X.Y>` (and forward to `main`) | next publish |
| Docs for the next release | `main` | at GA, when `v<X.Y>` is registered |

The PR preview link opens the PR's own content:

- A docs PR to `main` is previewed as a "Next (this PR)" version, which the
  preview lane adds first in `docs.yml`. The released versions stay in the
  version menu, built from their release branches.
- A docs PR to `release-<X.Y>` is previewed as `v<X.Y>`. No `next` is added.

The published site has no `next` version.

## Publishing

Publishing is manual: run **Publish Fern Docs (trigger)**
(`publish-fern-docs.yaml`) with `ref: main`. Release tags do not publish docs.
Publish after a release is out, since a released version shows the tip of its
release branch.

Do not publish from a release branch: a publish replaces the whole site, and
a release branch's `docs.yml` does not list the other versions.

## Validation

- `fern-docs-ci.yaml` runs the nav check and `fern check` on docs PRs, and on
  docs pushes to `release-*.*`.
- Locally: `python3 ./tools/check-fern-nav.py fern` and
  `(cd fern && fern check)`. `fern docs dev` shows only `main`'s working tree:
  ref-backed versions can't be previewed locally. Use the PR preview.

## New Release: When `<X.Y>` Reaches GA

1. **Right after the cut**, on `release-<X.Y>`: make the branch's own docs its
   default version. In its `fern/docs.yml`, for each product, the first entry
   under `versions:` must be `path: products/<product>.yml`:

   ```yaml
   versions:
     - display-name: "v<X.Y>"
       slug: v<X.Y>
       path: products/self-hosted.yml
   ```

   Otherwise Fern builds whatever that branch lists first, which after the cut
   is the previous release.

2. **At GA**, on `main`: in `fern/docs.yml`, for each product, add a `v<X.Y>`
   entry at the top of `versions:`:

   ```yaml
   versions:
     - display-name: "v<X.Y>"
       slug: v<X.Y>
       ref: release-<X.Y>
     - display-name: "v<X.Y-1>"
       slug: v<X.Y-1>
       ref: release-<X.Y-1>
   ```

   In the PR preview, open pages and API endpoints under `/<product>/v<X.Y>/`
   and confirm they show the release's content.

3. Merge, then run **Publish Fern Docs (trigger)** with `ref: main`.

## End of Life

For a version whose docs are hosted outside this site (`v2.2x`): point its
`docs.yml` entries at `archived-versions.yml` and add redirects for
`/<product>/v<X.Y>/:slug*`, as the `v2.2x` entries do.

Versions built here (`v3.0` and later) have no external copy to redirect to.
Until a policy is agreed, keep the entry and add `availability: deprecated`,
which shows a warning banner on every page of that version.
