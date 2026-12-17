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
	"strings"
	"sync"
)

const (
	Version     = "nodepool-scheduling-v2"
	OrgUnitLock = Version + "-org-writes"
)

var ErrMigrating = errors.New("node pool scheduling migration in progress, retry later")

type legacyTenant struct{}

func Legacy(ctx context.Context) bool {
	return ctx.Value(legacyTenant{}) != nil
}

type Guard struct {
	db    *sql.DB
	query string
	slots chan struct{}
}

// Default is configured by both service entrypoints before starting workers.
var Default Guard

func NewClusterGuard(db *sql.DB, schema string) Guard {
	if schema == "" {
		schema = "cluster_service"
	}
	table := `"` + strings.ReplaceAll(schema, `"`, `""`) + `".nodepool_system_settings_migration_control`
	g := newGuard(db)
	g.query = "SELECT status FROM " + table + " WHERE version = $1 AND tenant_id = $2"
	return g
}

// Org-unit-service has no access to cluster-service tables. Advisory locks
// coordinate the two service roles within the control-plane database.
func NewOrgUnitGuard(db *sql.DB) Guard { return newGuard(db) }

func newGuard(db *sql.DB) Guard {
	// Leave capacity for the actual writes while connections hold shared locks.
	var slots chan struct{}
	if maxOpen := db.Stats().MaxOpenConnections; maxOpen > 0 {
		slots = make(chan struct{}, maxOpen/2)
	}
	return Guard{db: db, slots: slots}
}

func noop() {}

// Begin holds a shared lock across a write. The migrator drains cluster
// writes first, then org-unit writes, before reading any migration inputs.
func (g Guard) Begin(ctx context.Context, tenant string) (context.Context, func(), error) {
	if g.db == nil || ctx.Value(legacyTenant{}) == tenant {
		return ctx, noop, nil
	}
	var status string
	if g.query != "" {
		err := g.db.QueryRowContext(ctx, g.query, Version, tenant).Scan(&status)
		switch {
		case errors.Is(err, sql.ErrNoRows), err == nil && status == "Completed":
			return ctx, noop, nil
		case err != nil:
			return ctx, noop, fmt.Errorf("read scheduling status: %w", err)
		case status == "Started":
			return ctx, noop, ErrMigrating
		}
	}
	if g.slots != nil {
		select {
		case g.slots <- struct{}{}:
		default:
			return ctx, noop, ErrMigrating
		}
	}
	freeSlot := func() {
		if g.slots != nil {
			<-g.slots
		}
	}
	// A cancelled HTTP request must not release the lock ahead of its writes.
	tx, err := g.db.BeginTx(context.WithoutCancel(ctx), nil)
	if err != nil {
		freeSlot()
		return ctx, noop, err
	}
	release := sync.OnceFunc(func() {
		_ = tx.Rollback()
		freeSlot()
	})
	if g.query == "" {
		var ok bool
		if err = tx.QueryRowContext(ctx, "SELECT pg_try_advisory_xact_lock_shared(hashtext($1), $2::integer)", OrgUnitLock, tenant).Scan(&ok); err != nil {
			release()
			return ctx, noop, fmt.Errorf("lock org unit scheduling: %w", err)
		}
		if !ok {
			release()
			return ctx, noop, ErrMigrating
		}
		return ctx, release, nil
	}
	if err = tx.QueryRowContext(ctx, g.query+" FOR SHARE NOWAIT", Version, tenant).Scan(&status); err != nil {
		release()
		return ctx, noop, fmt.Errorf("lock scheduling status: %w", err)
	}
	switch status {
	case "Before", "Failed":
		return context.WithValue(ctx, legacyTenant{}, tenant), release, nil
	case "Completed":
		release()
		return ctx, noop, nil
	default:
		release()
		return ctx, noop, ErrMigrating
	}
}
