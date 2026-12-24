/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"net/http"

	"github.com/dsx-ai-factory/run-ai/control-plane/datavolumes-service/internal/generated/pkg/api"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("parseConflictOnCreateError", func() {
	It("returns the original error, without details, when the conflict matches no known constraint", func() {
		conflictErr := &api.Error{
			Code:    http.StatusConflict,
			Message: "Failed to create datavolume",
			Details: "Key (tenant_id, some_column)=(1, x) already exists.",
		}

		res := parseConflictOnCreateError(conflictErr)

		Expect(res.Code).To(Equal(http.StatusConflict))
		apiErr, ok := res.Body.(api.Error)
		Expect(ok).To(BeTrue())
		Expect(apiErr.Code).To(BeEquivalentTo(http.StatusConflict))
		Expect(apiErr.Message).To(Equal("Failed to create datavolume"))
		Expect(apiErr.Details).To(BeEmpty())
	})
})
