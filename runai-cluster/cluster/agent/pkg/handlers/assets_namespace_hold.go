/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package handlers

import (
	"strconv"
	"time"

	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	assetsApi "github.com/dsx-ai-factory/run-ai/runai-clients/assets-service-client/generated"
	"github.com/rs/zerolog/log"
)

// maxProjectNamespaceHold bounds how long the sync cursor waits for the
// namespace of a project-scoped asset's project. After that the cursor moves
// past the asset, as it did before the hold existed.
const maxProjectNamespaceHold = 2 * time.Minute

// projectNamespaceHold keeps the sync cursor before project-scoped assets
// whose project namespace is not resolved yet, typically because the project
// was created a moment before the asset. The builders skip such assets, and
// the control plane only sends an asset again when it changes, so moving the
// cursor past them would leave them out of the cluster. The zero value is
// ready to use. The hold is in memory: after an agent restart the window of
// an asset that still waits starts again.
type projectNamespaceHold struct {
	firstSeen map[string]time.Time
}

// cursorAfterBatch returns the sync counter to store after a batch whose
// highest update is highestUpdate, and whether it holds the cursor before
// one of the waiting updates. The cursor stops right before the lowest
// waiting update that has waited less than maxProjectNamespaceHold, so the
// next poll fetches it again. Assets that no longer wait are forgotten.
func (h *projectNamespaceHold) cursorAfterBatch(highestUpdate int64, waiting []AssetsFromBackend, now time.Time) (int64, bool) {
	cursor := highestUpdate
	holding := false
	stillWaiting := make(map[string]time.Time, len(waiting))

	for _, update := range waiting {
		firstSeen, found := h.firstSeen[update.Meta.Id]
		if !found {
			firstSeen = now
		}
		stillWaiting[update.Meta.Id] = firstSeen

		if now.Sub(firstSeen) >= maxProjectNamespaceHold {
			log.Warn().Msgf("Gave up waiting for the project namespace of asset %s (update %d) after %s", update.Meta.Name, update.UpdateCount, maxProjectNamespaceHold)
			continue
		}

		if update.UpdateCount-1 < cursor {
			cursor = update.UpdateCount - 1
			holding = true
		}
	}

	h.firstSeen = stillWaiting
	return cursor, holding
}

// assetsWaitingForProjectNamespace returns the updates the builders would
// skip because their project has no resolved namespace on this cluster yet:
// project-scoped, not deleted, not a private credential (those go to the
// default namespace), with a project ID that is not in the project to
// namespace map. If the projects cannot be listed it returns nothing, so the
// cursor moves on as before.
func (ah *AssetsHandler) assetsWaitingForProjectNamespace(updates []AssetsFromBackend) []AssetsFromBackend {
	projectToNamespace, err := ah.ProjectToNamespaceList()
	if err != nil {
		return nil
	}

	var waiting []AssetsFromBackend
	for _, update := range updates {
		if update.IsDeleted || update.Meta.Scope != assetsApi.SCOPE_PROJECT {
			continue
		}

		if ah.assetGroup == AssetGroupCredentials && convutils.BoolIsTrue(update.Meta.Private.Get()) {
			continue
		}

		projectIdPtr := update.Meta.ProjectId.Get()
		if projectIdPtr == nil {
			continue
		}

		if namespace := projectToNamespace[strconv.Itoa(int(*projectIdPtr))]; namespace == "" {
			waiting = append(waiting, update)
		}
	}

	return waiting
}
