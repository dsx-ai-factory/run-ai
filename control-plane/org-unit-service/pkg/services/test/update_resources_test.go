/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package test

import (
	"context"

	clusteropenapi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/database/models"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/services"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/utils/ptr"
)

var _ = Describe("Update org unit resources", func() {
	// Memory quota is only active on node pools with CPU quota enabled.
	nodePools := map[string]clusteropenapi.NodepoolMinimal{"1": {
		Id:                     "1",
		Name:                   "default",
		SchedulingCapabilities: &clusteropenapi.SchedulingCapabilities{Quota: true, CpuQuota: true, Ranks: true, Limits: true},
	}}

	DescribeTable("stores memory quota in the unit of the request",
		func(storedValue float64, storedUnits models.Units, requestValue float64, requestUnits api.Units, wantUnits models.Units) {
			orgUnitData := models.OrgUnitData{Resources: []models.Resources{{
				NodePoolId:     "1",
				NodePoolName:   "default",
				GpuDeserved:    ptr.To(0.0),
				MemoryDeserved: ptr.To(storedValue),
				MemoryUnits:    storedUnits,
			}}}
			request := []api.ResourcesNullable{{
				NodePool: &api.ResourcesNodePool{Id: "1", Name: "default"},
				Gpu:      api.ResourcesNullableGpu{Deserved: ptr.To(0.0)},
				Memory:   &api.ResourcesMemory{Deserved: ptr.To(requestValue), Units: requestUnits},
			}}

			newResources, err := services.ApiResourcesToModel(context.Background(), request, false, nodePools, true, map[string]uuid.UUID{})
			Expect(err).NotTo(HaveOccurred())
			services.UpdateOrgUnitDataResources(newResources, &orgUnitData)

			Expect(orgUnitData.Resources[0].MemoryDeserved).To(Equal(ptr.To(requestValue)))
			Expect(orgUnitData.Resources[0].MemoryUnits).To(Equal(wantUnits))
		},
		Entry("stored MB, request GB", 1000.0, models.MB, 2.0, api.UNITS_GB, models.GB),
		Entry("stored Mib, request GB", -1.0, models.Mib, 10.0, api.UNITS_GB, models.GB),
		Entry("stored GB, request MB", 1.0, models.GB, 4000.0, api.UNITS_MB, models.MB),
		Entry("same units", 1000.0, models.MB, 3000.0, api.UNITS_MB, models.MB),
	)

	It("keeps the stored memory unit when the request has no memory section", func() {
		orgUnitData := models.OrgUnitData{Resources: []models.Resources{{
			NodePoolId:     "1",
			NodePoolName:   "default",
			GpuDeserved:    ptr.To(0.0),
			MemoryDeserved: ptr.To(2.0),
			MemoryUnits:    models.GB,
		}}}
		request := []api.ResourcesNullable{{
			NodePool: &api.ResourcesNodePool{Id: "1", Name: "default"},
			Gpu:      api.ResourcesNullableGpu{Deserved: ptr.To(1.0)},
		}}

		newResources, err := services.ApiResourcesToModel(context.Background(), request, false, nodePools, true, map[string]uuid.UUID{})
		Expect(err).NotTo(HaveOccurred())
		services.UpdateOrgUnitDataResources(newResources, &orgUnitData)

		Expect(orgUnitData.Resources[0].MemoryUnits).To(Equal(models.GB))
	})
})
