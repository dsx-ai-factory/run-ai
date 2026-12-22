/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package trainingoperator

import (
	"fmt"
	"strings"

	"github.com/Masterminds/semver/v3"
)

const minJAXVersion = "1.9.0"

var imageVersions = map[string]string{
	"v1-93c5489": "1.9.4",
	"v1-d6eb98e": "1.9.3",
	"v1-3f15cb8": "1.9.2",
	"v1-5c0e763": "1.9.1",
	"v1-5170a36": "1.9.0",
	"v1-04f9f13": "1.8.1",
	"v1-9e52eb7": "1.8.0",
	"v1-855e096": "1.7.0",
}

func NonMPISchemesForImage(image string) ([]string, error) {
	reference, _, _ := strings.Cut(image, "@")
	separator := strings.LastIndex(reference, ":")

	if separator <= strings.LastIndex(reference, "/") {
		return nil, fmt.Errorf("training operator image %q has no version tag", image)
	}

	tag := reference[separator+1:]
	// Upstream training-v1 images use hash tags rather than release versions.
	if version, ok := imageVersions[tag]; ok {
		return NonMPISchemes(version)
	}

	version, err := semver.StrictNewVersion(strings.TrimPrefix(tag, "v"))
	if err != nil {
		return nil, fmt.Errorf("determine training operator version from image %q: %w", image, err)
	}

	return NonMPISchemes(version.String())
}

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
