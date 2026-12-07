#!/usr/bin/env python3
# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0
"""Register a released version in fern/docs.yml.

Adds, at the top of every product's `versions:` list, an entry that builds the
version from its release branch:

    - display-name: "v<X.Y>"
      slug: v<X.Y>
      path: versions/v<X.Y>/fern/products/<product>.yml

<product> is the basename of the product's own `path:` (products/<product>.yml).
The first entry is the default version, so the new release becomes the
default. Products that already list v<X.Y> are left alone, so re-running is
safe. Edits the file as text to keep its comments and layout. See
fern/VERSIONING.md.

Usage:
    tools/add-fern-version.py X.Y [FERN_DIR]     # default: ./fern

Exits 0 when the file was changed or already had the version, 2 on bad input.
"""

from __future__ import annotations

import os
import re
import sys

VERSION_RE = re.compile(r"^[0-9]+\.[0-9]+$")
PRODUCT_RE = re.compile(r"^(?P<indent>\s*)- display-name:")
PRODUCT_PATH_RE = re.compile(r"^\s*path:\s*[\"']?products/(?P<name>[\w.-]+)\.yml")
VERSIONS_RE = re.compile(r"^(?P<indent>\s*)versions:\s*$")
ITEM_RE = re.compile(r"^(?P<indent>\s*)- ")


def add_version(lines: list[str], version: str) -> tuple[list[str], list[str]]:
    """Return the new lines and the products that got the version."""
    out: list[str] = []
    added: list[str] = []
    in_products = False
    product_indent = None
    product_name = None
    i = 0
    while i < len(lines):
        line = lines[i]
        if re.match(r"^products:\s*$", line):
            in_products = True
        elif in_products and line.strip() and not line[0].isspace() and not line.lstrip().startswith("#"):
            in_products = False  # next top-level key

        match = PRODUCT_RE.match(line) if in_products else None
        if match and (product_indent is None or len(match.group("indent")) == product_indent):
            product_indent = len(match.group("indent"))
            product_name = None

        path = PRODUCT_PATH_RE.match(line) if in_products else None
        if path and product_name is None:
            product_name = path.group("name")

        versions = VERSIONS_RE.match(line) if in_products else None
        if versions and product_name:
            out.append(line)
            i += 1
            # Find the list items' indent and whether this version is listed.
            block = []
            while i < len(lines) and (not lines[i].strip() or lines[i].startswith(versions.group("indent") + " ")):
                block.append(lines[i])
                i += 1
            item_indent = next((ITEM_RE.match(b).group("indent") for b in block if ITEM_RE.match(b)), None)
            if item_indent is None:
                item_indent = versions.group("indent") + "  "
            listed = any(re.match(rf"^\s*slug:\s*[\"']?v{re.escape(version)}[\"']?\s*$", b) for b in block)
            if not listed:
                pad = item_indent + "  "
                out += [
                    f'{item_indent}- display-name: "v{version}"\n',
                    f"{pad}slug: v{version}\n",
                    f"{pad}path: versions/v{version}/fern/products/{product_name}.yml\n",
                ]
                added.append(product_name)
            out += block
            continue

        out.append(line)
        i += 1
    return out, added


def main(argv: list[str]) -> int:
    if len(argv) < 2 or not VERSION_RE.match(argv[1]):
        print("usage: add-fern-version.py X.Y [FERN_DIR]", file=sys.stderr)
        return 2
    version = argv[1]
    docs_yml = os.path.join(argv[2] if len(argv) > 2 else "fern", "docs.yml")
    if not os.path.isfile(docs_yml):
        print(f"error: no such file: {docs_yml}", file=sys.stderr)
        return 2

    with open(docs_yml, encoding="utf-8") as handle:
        lines = handle.readlines()
    new_lines, added = add_version(lines, version)
    if not added:
        print(f"v{version} is already registered in {docs_yml}; nothing to do")
        return 0
    with open(docs_yml, "w", encoding="utf-8") as handle:
        handle.writelines(new_lines)
    print(f"registered v{version} in {docs_yml} for: {', '.join(added)}")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
