/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package test

import (
	_ "embed"
	"encoding/json"
	"fmt"

	kartav1alpha1 "github.com/run-ai/karta/pkg/api/runai/v1alpha1"
)

// Exported from source.BuildDynamoGraphDeploymentV1beta1 in workloads so plugin
// tests exercise the production mapping without depending on the control plane.
//
//go:embed testdata/dynamo-v1beta1-karta.json
var dynamoV1beta1KartaJSON []byte

func NewDynamoV1beta1Karta() (*kartav1alpha1.Karta, error) {
	var definition kartav1alpha1.Karta
	if err := json.Unmarshal(dynamoV1beta1KartaJSON, &definition); err != nil {
		return nil, fmt.Errorf("decode Dynamo v1beta1 Karta fixture: %w", err)
	}
	return &definition, nil
}
