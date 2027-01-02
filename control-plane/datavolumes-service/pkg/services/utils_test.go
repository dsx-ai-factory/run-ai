/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"math"
	"net/http"

	"github.com/dsx-ai-factory/run-ai/control-plane/datavolumes-service/internal/generated/pkg/api"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("validateGetVolumesRequest", func() {
	DescribeTable("valid requests",
		func(requestType api.DatavolumeRequestType, usableInProjectId string) {
			Expect(validateGetVolumesRequest(requestType, usableInProjectId)).To(BeNil())
		},
		Entry("Originated without usableInProjectId", api.DATAVOLUMEREQUESTTYPE_ORIGINATED, ""),
		Entry("UsableInProject with usableInProjectId", api.DATAVOLUMEREQUESTTYPE_USABLE_IN_PROJECT, "10"),
	)

	DescribeTable("invalid requests",
		func(requestType api.DatavolumeRequestType, usableInProjectId string, expectedMessage string) {
			apiErr := validateGetVolumesRequest(requestType, usableInProjectId)
			Expect(apiErr).NotTo(BeNil())
			Expect(apiErr.Code).To(BeEquivalentTo(http.StatusBadRequest))
			Expect(apiErr.Message).To(Equal(expectedMessage))
		},
		Entry("Originated with usableInProjectId", api.DATAVOLUMEREQUESTTYPE_ORIGINATED, "10",
			"usableInProjectId is not allowed when requestType is Originated"),
		Entry("UsableInProject without usableInProjectId", api.DATAVOLUMEREQUESTTYPE_USABLE_IN_PROJECT, "",
			"usableInProjectId is required when requestType is UsableInProject"),
		Entry("empty requestType", api.DatavolumeRequestType(""), "10",
			"requestType is required"),
		Entry("unknown requestType", api.DatavolumeRequestType("blabla"), "10",
			"invalid requestType, must be one of: Originated, UsableInProject"),
		Entry("requestType matching is case sensitive", api.DatavolumeRequestType("originated"), "",
			"invalid requestType, must be one of: Originated, UsableInProject"),
	)
})

var _ = Describe("parseFromToUuids", func() {
	fromUuid := uuid.MustParse("6f1c1f3e-8a43-4b8e-9d1c-0f9b0f6b8a01")
	toUuid := uuid.MustParse("0a9e2d47-3c5b-4f6a-8e7d-1b2c3d4e5f60")

	DescribeTable("valid input",
		func(fromStr string, toStr string, expectedFrom *uuid.UUID, expectedTo *uuid.UUID) {
			from, to, apiErr := parseFromToUuids(fromStr, toStr)
			Expect(apiErr).To(BeNil())
			Expect(from).To(Equal(expectedFrom))
			Expect(to).To(Equal(expectedTo))
		},
		Entry("both empty", "", "", nil, nil),
		Entry("both valid", fromUuid.String(), toUuid.String(), &fromUuid, &toUuid),
		Entry("only from", fromUuid.String(), "", &fromUuid, nil),
		Entry("only to", "", toUuid.String(), nil, &toUuid),
	)

	DescribeTable("invalid input",
		func(fromStr string, toStr string, expectedMessage string) {
			from, to, apiErr := parseFromToUuids(fromStr, toStr)
			Expect(from).To(BeNil())
			Expect(to).To(BeNil())
			Expect(apiErr).NotTo(BeNil())
			Expect(apiErr.Code).To(BeEquivalentTo(http.StatusBadRequest))
			Expect(apiErr.Message).To(Equal(expectedMessage))
		},
		Entry("invalid from", "not-a-uuid", "", "From field must be a valid uuid. <not-a-uuid>"),
		Entry("invalid from with valid to", "not-a-uuid", toUuid.String(), "From field must be a valid uuid. <not-a-uuid>"),
		Entry("invalid to", "", "not-a-uuid", "To field must be a valid uuid. <not-a-uuid>"),
		Entry("valid from with invalid to discards from", fromUuid.String(), "not-a-uuid", "To field must be a valid uuid. <not-a-uuid>"),
	)
})

var _ = Describe("setDefaultLimit", func() {
	DescribeTable("normalizes the limit",
		func(limit int32, expected int32) {
			Expect(setDefaultLimit(limit)).To(Equal(expected))
		},
		Entry("zero falls back to the default", int32(0), int32(200)),
		Entry("negative is raised to the minimum", int32(-5), int32(1)),
		Entry("min int32 is raised to the minimum", int32(math.MinInt32), int32(1)),
		Entry("minimum is kept", int32(1), int32(1)),
		Entry("maximum is kept", int32(500), int32(500)),
		Entry("above maximum is capped", int32(501), int32(500)),
		Entry("max int32 is capped", int32(math.MaxInt32), int32(500)),
	)
})
