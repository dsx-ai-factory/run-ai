/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package gitsync

import (
	mapset "github.com/deckarep/golang-set/v2"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/controlplane/api/specset/parser"
)

const (
	Name       = "name"
	Repository = "repository"
	Path       = "path"
	Secret     = "secret"
	Revision   = "rev"
	SizeLimit  = "size-limit"

	ParserName = "GitSyncParser"
)

var (
	GitSync = []string{Name, Repository, Path, Secret, Revision, SizeLimit}
)

// name=NAME,repository=REPO,path=PATH,secret=SECRET,rev=REVISION,size-limit=SIZE_LIMIT

func NewParser(cmv string) *parser.AttributeMapper {
	return parser.NewAttributeMapper(cmv, parser.NewLooseMapParser(ParserName, mapset.NewSet[string](GitSync...)))
}
