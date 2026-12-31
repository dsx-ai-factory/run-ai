/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package utils

import (
	"github.com/stretchr/testify/assert"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	gwv1 "sigs.k8s.io/gateway-api/apis/v1"
	"testing"
)

func TestHTTPRouteAccepted(t *testing.T) {
	t.Run("should return true when Accepted condition is True", func(t *testing.T) {
		status := gwv1.HTTPRouteStatus{
			RouteStatus: gwv1.RouteStatus{
				Parents: []gwv1.RouteParentStatus{{
					Conditions: []metav1.Condition{{
						Type:   string(gwv1.RouteConditionAccepted),
						Status: metav1.ConditionTrue,
					}},
				}},
			},
		}
		accepted, msg := HTTPRouteAccepted(status)
		assert.True(t, accepted)
		assert.Empty(t, msg)
	})

	t.Run("should return false when Accepted condition is False", func(t *testing.T) {
		status := gwv1.HTTPRouteStatus{
			RouteStatus: gwv1.RouteStatus{
				Parents: []gwv1.RouteParentStatus{{
					Conditions: []metav1.Condition{{
						Type:    string(gwv1.RouteConditionAccepted),
						Status:  metav1.ConditionFalse,
						Message: "gateway not found",
					}},
				}},
			},
		}
		accepted, msg := HTTPRouteAccepted(status)
		assert.False(t, accepted)
		assert.Equal(t, "gateway not found", msg)
	})

	t.Run("should return false when no parents exist", func(t *testing.T) {
		status := gwv1.HTTPRouteStatus{}
		accepted, msg := HTTPRouteAccepted(status)
		assert.False(t, accepted)
		assert.Contains(t, msg, "no gateway")
	})

	t.Run("should return false when parents exist but no Accepted condition", func(t *testing.T) {
		status := gwv1.HTTPRouteStatus{
			RouteStatus: gwv1.RouteStatus{
				Parents: []gwv1.RouteParentStatus{{
					Conditions: []metav1.Condition{{
						Type:   string(gwv1.RouteConditionResolvedRefs),
						Status: metav1.ConditionTrue,
					}},
				}},
			},
		}
		accepted, msg := HTTPRouteAccepted(status)
		assert.False(t, accepted)
		assert.Contains(t, msg, "accepted")
	})
}
