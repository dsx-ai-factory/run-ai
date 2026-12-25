/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package test

import (
	"testing"

	cache_testing "github.com/dsx-ai-factory/run-ai/runai-common-packages/cache/v2/testing"
	runai_config "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestNodeService(t *testing.T) {
	RegisterFailHandler(Fail)
	defer runai_config.FlushAll()

	cache_testing.EnableCache()
	t.Cleanup(cache_testing.DisableCache)

	RunSpecs(t, "Node service tests")
}
