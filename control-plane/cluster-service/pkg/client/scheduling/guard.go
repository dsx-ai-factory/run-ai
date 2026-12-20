/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

// Package scheduling coordinates node pool and org unit writes during upgrades.
package scheduling

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

const (
	Version   = "nodepool-scheduling-v2"
	WriteLock = Version + "-writes"
)

var ErrMigrating = errors.New("node pool scheduling migration in progress, retry later")

type legacyTenant struct{}

func Legacy(ctx context.Context) bool {
	return ctx.Value(legacyTenant{}) != nil
}

// CheckWrite reads the tenant marker without reserving a connection for the
// lifetime of the request. No enrollment means a fresh install or a new tenant.
func CheckWrite(ctx context.Context, db *sql.DB, tenant string) (context.Context, error) {
	if ctx.Value(legacyTenant{}) == tenant {
		return ctx, nil
	}
	var status string
	err := db.QueryRowContext(ctx, "SELECT status FROM nodepool_system_settings_migration_control WHERE version = $1 AND tenant_id = $2", Version, tenant).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return ctx, nil
	}
	if err != nil {
		return ctx, fmt.Errorf("read scheduling status: %w", err)
	}
	switch status {
	case "Before", "Failed":
		return context.WithValue(ctx, legacyTenant{}, tenant), nil
	case "Started":
		return ctx, ErrMigrating
	case "Completed":
		return ctx, nil
	default:
		return ctx, fmt.Errorf("unknown scheduling status %q", status)
	}
}
