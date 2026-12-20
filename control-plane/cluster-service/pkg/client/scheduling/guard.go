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

const statusSQL = "SELECT status FROM nodepool_system_settings_migration_control WHERE version = $1 AND tenant_id = $2"

type legacyTenant struct{}

func Legacy(ctx context.Context) bool {
	return ctx.Value(legacyTenant{}) != nil
}

// CheckWrite reads the tenant marker without reserving a connection for the
// lifetime of the request. No enrollment means a fresh install or a new tenant.
func CheckWrite(ctx context.Context, db *sql.DB, tenant string) (context.Context, error) {
	var status string
	err := db.QueryRowContext(ctx, statusSQL, Version, tenant).Scan(&status)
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

// LockLegacyWrite closes the gap between validating a legacy request and
// saving its model. Started must wait for earlier writes to commit. An edit
// reaching the database after activation must reload the migrated flags.
func LockLegacyWrite(ctx context.Context, tx interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, tenant int32) error {
	if !Legacy(ctx) {
		return nil
	}
	var status string
	err := tx.QueryRowContext(ctx, statusSQL+" FOR SHARE", Version, tenant).Scan(&status)
	if err != nil {
		return fmt.Errorf("lock scheduling status: %w", err)
	}
	if status != "Before" && status != "Failed" {
		return ErrMigrating
	}
	return nil
}
