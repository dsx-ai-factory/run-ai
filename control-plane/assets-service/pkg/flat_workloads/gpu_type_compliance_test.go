/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package flat_workloads

import (
	"context"

	"github.com/dsx-ai-factory/run-ai/control-plane/assets-service/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/assets-service/pkg/services/response_patching"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/auth"
	policyApi "github.com/dsx-ai-factory/run-ai/runai-clients/policy-service-client/generated"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = DescribeTable("compute asset GPU type compliance", func(spec map[string]interface{}, wantCompliant bool) {
	meta := api.AssetMeta{Id: uuid.NewString(), Kind: api.ASSETKIND_COMPUTE}
	compliance := &api.ComplianceInfo{}
	order := map[string][]string{}
	rules := map[string]interface{}{"gpuType": map[string]interface{}{
		"required": true, "options": []interface{}{map[string]interface{}{"value": "H100"}},
	}}
	validateComplianceOfAsset(context.Background(), assetChanInfo{
		patchingPtrs: response_patching.ResponsePatchingPtrs{Meta: &meta, Spec: &spec, ComplianceInfo: &compliance},
		workloadType: auth.WorkloadTypeWorkspace, rules: rules, defaultFromOrder: policyApi.DefaultFromOrder{Worker: &order},
	})
	Expect(compliance.Compliance).To(Equal(wantCompliant))
	if !wantCompliant {
		Expect(compliance.Reason).To(HaveLen(1))
		Expect(compliance.Reason[0].Field).To(HaveValue(Equal("gpuType")))
	}
},
	Entry("specific allowed model", map[string]interface{}{"gpuType": "H100"}, true),
	Entry("specific conflicting model", map[string]interface{}{"gpuType": "A100"}, false),
	Entry("legacy asset leaves model selection to the caller", map[string]interface{}{}, true),
)
