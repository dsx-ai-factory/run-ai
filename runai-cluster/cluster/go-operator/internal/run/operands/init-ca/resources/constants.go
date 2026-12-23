/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package resources

const (
	// SnapshotOptInLabel is user-set on the pod template, and is the restore
	// webhook's objectSelector. It is a label rather than an annotation for
	// exactly that reason: an objectSelector cannot match annotations.
	SnapshotOptInLabel = "run.ai/snapshot"
	// SnapshotRestoreWebhookPath is where the restore webhook is served. The
	// go-operator writes it into the webhook configuration's clientConfig and
	// the anyworkload-controller registers it on its webhook server; if they
	// disagreed the API server would call a path nothing answers.
	SnapshotRestoreWebhookPath = "/mutate-pod-snapshot-restore"
)
