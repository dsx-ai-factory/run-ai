/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package orchestrator2

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// defaultKey is the ListenerPolicy spec field holding the settings applied to
// every listener of the Gateway.
const defaultKey = "default"

// policy wraps a spec in a KGateway policy object, the shape the probe reads.
func policy(spec map[string]any) map[string]any {
	return map[string]any{"spec": spec}
}

// httpSettings builds a httpSettings block enabling the given upgrades.
func httpSettings(upgrades ...any) map[string]any {
	return map[string]any{"httpSettings": map[string]any{"upgradeConfig": map[string]any{"enabledUpgrades": upgrades}}}
}

func TestListenerPolicyEnablesWebSocket(t *testing.T) {
	perPort := func(settings map[string]any) []any {
		return []any{map[string]any{"port": int64(443), "listener": settings}}
	}

	tests := []struct {
		name string
		spec map[string]any
		want bool
	}{
		{"default websocket", map[string]any{defaultKey: httpSettings("websocket")}, true},
		{"case-insensitive", map[string]any{defaultKey: httpSettings("WebSocket")}, true},
		{"default other upgrade only", map[string]any{defaultKey: httpSettings("CONNECT")}, false},
		{"no upgradeConfig", map[string]any{defaultKey: map[string]any{"httpSettings": map[string]any{}}}, false},
		{"only in perPort", map[string]any{"perPort": perPort(httpSettings("websocket"))}, true},
		{"empty spec", map[string]any{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, listenerPolicyEnablesWebSocket(policy(tt.spec)))
		})
	}
}

func TestHTTPListenerPolicyEnablesWebSocket(t *testing.T) {
	on := policy(map[string]any{"upgradeConfig": map[string]any{"enabledUpgrades": []any{"websocket"}}})
	off := policy(map[string]any{})

	assert.True(t, httpListenerPolicyEnablesWebSocket(on))
	assert.False(t, httpListenerPolicyEnablesWebSocket(off))
}

func TestPolicyTargetsGateway(t *testing.T) {
	p := policy(map[string]any{"targetRefs": []any{
		map[string]any{"group": "gateway.networking.k8s.io", "kind": "Gateway", "name": "runai-gateway"},
	}})

	assert.True(t, policyTargetsGateway(p, "runai-gateway"))
	assert.False(t, policyTargetsGateway(p, "other"))
	assert.False(t, policyTargetsGateway(policy(map[string]any{}), "runai-gateway"))
}
