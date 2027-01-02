/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package tests

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	controller "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/controllers/run"
	outils "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/operands/utils"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/go-operator/pkg/util"
)

func TestGlobalSubResources(t *testing.T) {
	t.Run("Resources", func(t *testing.T) {
		t.Run("should populate global sub-resources to relevant operands objects", func(t *testing.T) {
			f := newFixture(t)

			// Prepare
			// Maps a global resource name to it's test case
			cases := map[string]struct {
				// Operands of which their objects should not be populated with this global resources
				excludedOperands map[string]struct{}
				// Object kinds that should be populated with this global resources
				relevantObjects []client.Object
				// The expected resources that should be populated on the relevant objects
				expectedSubResources []interface{}
			}{
				"security-context": {
					excludedOperands: util.SliceToMap([]string{
						"cert-manager-webhook-dynu",
						"mps-server",
						"runai-scheduler",
					}),
					relevantObjects: []client.Object{
						&appsv1.Deployment{},
						&appsv1.StatefulSet{},
						&appsv1.DaemonSet{},
					},
					expectedSubResources: []interface{}{
						outils.GlobalSecurityContext(f.runaiConfig),
					},
				},
				"volumes": {
					excludedOperands: util.SliceToMap([]string{}),
					relevantObjects: []client.Object{
						&appsv1.Deployment{},
						&appsv1.StatefulSet{},
						&appsv1.DaemonSet{},
					},
					expectedSubResources: util.SliceToInterface(outils.GlobalVolumes(f.runaiConfig)),
				},
				"volume-mounts": {
					excludedOperands: util.SliceToMap([]string{}),
					relevantObjects: []client.Object{
						&appsv1.Deployment{},
						&appsv1.StatefulSet{},
						&appsv1.DaemonSet{},
					},
					expectedSubResources: util.SliceToInterface(outils.GlobalVolumes(f.runaiConfig)),
				},
			}

			// Act
			hybridClient := f.hybridClient()
			managedOperands := controller.NewManagedOperands(f.apiCtx, hybridClient, hybridClient, f.runaiConfig)
			resources, err := controller.ResourcesForOperands(f.apiCtx,
				managedOperands.GetRemoteClusterEnabled())

			// Assert
			require.NoError(t, err)
			require.NotEmpty(t, resources.CreateOrUpdate)

			// For each case, check that the relevant objects are populated with the expected resources
			for name, c := range cases {
				for _, resource := range resources.CreateOrUpdate {
					if _, ok := c.excludedOperands[resource.OperandName()]; ok {
						continue
					}

					object, err := resource.Object(context.Background())
					require.NoError(t, err)

					if !isRelevantObject(object, c.relevantObjects) {
						continue
					}

					for _, expectedSubResource := range c.expectedSubResources {
						expectedSubResourceJson, err := json.Marshal(expectedSubResource)
						require.NoError(t, err)
						objectJson, err := json.Marshal(object)
						require.NoError(t, err)

						assert.Contains(t, string(objectJson), string(expectedSubResourceJson), name)
					}
				}
			}
		})
	})
}

func isRelevantObject(object client.Object, relevantObjects []client.Object) bool {
	for _, relevantObject := range relevantObjects {
		if reflect.TypeOf(object) == reflect.TypeOf(relevantObject) {
			return true
		}
	}
	return false
}
