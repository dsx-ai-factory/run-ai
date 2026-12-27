/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package dao

import (
	"errors"
	"testing"

	cacheTesting "github.com/dsx-ai-factory/run-ai/runai-common-packages/cache/v2/testing"
	dbtesting "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/testing"
)

var errDB = errors.New("db down")

func newSQLMock(t *testing.T) dbtesting.Mocker {
	return dbtesting.SetSQLMock(t)
}

func newClustersCacheMock(t *testing.T) *cacheTesting.MockCacher {
	cacheMock := cacheTesting.SetMock(t)
	t.Cleanup(func() {
		cacheMock.On("Close").Return(nil).Maybe()
		cacheTesting.DisableCache()
	})
	return cacheMock
}

func expectExecInTx(mocker dbtesting.Mocker, rowsAffected int64, query string, args ...any) {
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(query, args...).Returns(rowsAffected)
	tx.Commit()
}

func expectExecErrorInTx(mocker dbtesting.Mocker, query string, args ...any) {
	tx := mocker.ExpectTransaction()
	tx.Begin()
	mocker.ExpectExec(query, args...).ReturnsError(errDB)
	tx.Rollback()
}
