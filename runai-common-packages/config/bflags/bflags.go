/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package bflags

import (
	"fmt"
	"strings"
)

// raw is set at link time: -ldflags "-X <this package>.raw=key=value,key=value".
var raw string

func NewParser() *Parser {
	return &Parser{rawBuildFlags: raw}
}

type Parser struct {
	rawBuildFlags string
}

func (p *Parser) Parse() (map[string]string, error) {
	flagValues := map[string]string{}
	if p.rawBuildFlags == "" {
		return flagValues, nil
	}
	for entry := range strings.SplitSeq(p.rawBuildFlags, ",") {
		key, value, ok := strings.Cut(entry, "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" {
			return nil, fmt.Errorf("malformed entry %q, want key=value", entry)
		}
		if _, duplicate := flagValues[key]; duplicate {
			return nil, fmt.Errorf("flag %q is set twice", key)
		}
		flagValues[key] = strings.TrimSpace(value)
	}
	return flagValues, nil
}
