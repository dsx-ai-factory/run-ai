/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package test_compute_asset_migration

import (
	"context"

	"github.com/dsx-ai-factory/run-ai/control-plane/assets-service/generated/pkg/api"
	dbTesting "github.com/dsx-ai-factory/run-ai/control-plane/assets-service/pkg/database/testing"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = It("preserves compute asset GPU types when the nullable column migration is replayed", func() {
	dbTesting.CleanTables()
	migrateTo(30010007, "down 30010006")
	db := runaidb.DB().Actual()
	Expect(db.Migrator().HasColumn("assets_compute", "gpu_type")).To(BeFalse())
	Expect(injectComputeAssets(context.Background(), uuid_compute_assets_a, "legacy", string(api.ASSETKIND_COMPUTE), "system")).To(Succeed())

	migrateTo(30010006, "up 30010007")
	var unspecified bool
	Expect(db.Raw("SELECT gpu_type IS NULL FROM assets_compute WHERE asset_id = ?", uuid_compute_assets_a).Scan(&unspecified).Error).To(Succeed())
	Expect(unspecified).To(BeTrue())

	Expect(db.Exec("UPDATE assets_compute SET gpu_type = 'A100' WHERE asset_id = ?", uuid_compute_assets_a).Error).To(Succeed())
	migrateTo(30010006, "up 30010007")
	var model string
	Expect(db.Raw("SELECT gpu_type FROM assets_compute WHERE asset_id = ?", uuid_compute_assets_a).Scan(&model).Error).To(Succeed())
	Expect(model).To(Equal("A100"))
})
