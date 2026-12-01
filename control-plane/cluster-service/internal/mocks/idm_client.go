/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package mocks

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"unicode"

	idm_client "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/client"
	idm "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/client/generated"
	iamutils "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/client/utils"
)

type IdmClient struct {
	idm_client.IIdm

	mu      sync.Mutex
	clients map[string]idm.Client
}

func NewIdmClient() idm_client.IIdm {
	return &IdmClient{clients: map[string]idm.Client{}}
}

func (m *IdmClient) CreateInternalClient(_ context.Context, req idm.ClientCreationRequest) (*idm.CreateInternalClient201Response, *http.Response, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.clients[req.ClientId]; exists {
		return nil, &http.Response{StatusCode: http.StatusConflict}, fmt.Errorf("client %s already exists", req.ClientId)
	}

	attributes := map[string]interface{}{iamutils.ClientTypeAttr: toSnake(string(req.Type))}
	if req.Attributes != nil && req.Attributes.RunaiClusterId != nil {
		attributes[iamutils.ClusterIdAttr] = *req.Attributes.RunaiClusterId
	}
	id := "id-" + req.ClientId
	m.clients[req.ClientId] = idm.Client{
		Id:         id,
		ClientId:   req.ClientId,
		Secret:     "secret-" + req.ClientId,
		Attributes: attributes,
	}
	return &idm.CreateInternalClient201Response{Id: &id}, &http.Response{StatusCode: http.StatusCreated}, nil
}

func (m *IdmClient) GetInternalClientByFilter(_ context.Context, filter string) ([]idm.Client, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	wanted := map[string]string{}
	for _, pair := range strings.Fields(filter) {
		key, value, ok := strings.Cut(pair, ":")
		if !ok {
			return nil, fmt.Errorf("unsupported filter %q", filter)
		}
		wanted[key] = value
	}

	var matches []idm.Client
	for _, c := range m.clients {
		if matchesAll(c, wanted) {
			matches = append(matches, c)
		}
	}
	return matches, nil
}

func (m *IdmClient) DeleteClient(_ context.Context, id string) (*http.Response, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for clientID, c := range m.clients {
		if c.Id == id || clientID == id {
			delete(m.clients, clientID)
		}
	}
	return &http.Response{StatusCode: http.StatusNoContent}, nil
}

func (m *IdmClient) AppendRedirectUriToInternalClient(_ context.Context, client idm.Client, uri string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	stored, ok := m.clients[client.ClientId]
	if !ok {
		return fmt.Errorf("client %s not found", client.ClientId)
	}
	if !strings.HasSuffix(uri, "/") {
		uri += "/"
	}
	uri += "*"
	if slices.Contains(stored.RedirectUris, uri) {
		return nil
	}
	stored.RedirectUris = append(stored.RedirectUris, uri)
	m.clients[client.ClientId] = stored
	return nil
}

func (m *IdmClient) MintInstallerBootstrapToken(_ context.Context, _ string, clusterID string) (string, error) {
	return "bootstrap-token-" + clusterID, nil
}

func matchesAll(c idm.Client, wanted map[string]string) bool {
	for key, value := range wanted {
		if got, ok := c.Attributes[key]; !ok || fmt.Sprint(got) != value {
			return false
		}
	}
	return true
}

func toSnake(s string) string {
	var b strings.Builder
	for i, r := range s {
		if unicode.IsUpper(r) {
			if i > 0 {
				b.WriteByte('_')
			}
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}
