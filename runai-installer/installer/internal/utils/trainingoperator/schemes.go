/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package trainingoperator

import (
	"fmt"

	"github.com/Masterminds/semver/v3"
)

const minJAXVersion = "1.9.0"

func NonMPISchemes(version string) ([]string, error) {
	v, err := semver.NewVersion(version)
	if err != nil {
		return nil, fmt.Errorf("parse training operator version %q: %w", version, err)
	}

	args := []string{"--enable-scheme=tfjob", "--enable-scheme=pytorchjob", "--enable-scheme=xgboostjob"}
	// Older operators exit if given a scheme they do not register.
	if !v.LessThan(semver.MustParse(minJAXVersion)) {
		args = append(args, "--enable-scheme=jaxjob")
	}

	return args, nil
}
