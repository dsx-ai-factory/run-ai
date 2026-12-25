/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package pre_hooks

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	semver "github.com/Masterminds/semver/v3"
	idmclient "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/client"
)

const (
	versionPath                 = "/_version"
	defaultControlPlaneClientID = "runai-internal.installer"
	versionRequestTimeout       = 30 * time.Second
)

var versionHTTPClient = &http.Client{
	Timeout: versionRequestTimeout,
}

func fetchBearerToken(cpURL, clientId, clientSecret string) (string, error) {
	if clientSecret == "" {
		return "", nil
	}
	if clientId == "" {
		clientId = defaultControlPlaneClientID
	}
	idmClient := idmclient.NewIdmExternalClient(cpURL)
	tokenResponse, err := idmClient.ClientCredentialsLogin(context.Background(), clientId, clientSecret)
	if err != nil {
		return "", fmt.Errorf("failed to obtain bearer token from control plane: %w", err)
	}
	return *tokenResponse.AccessToken, nil
}

func getControlPlaneVersion(url, bearerToken string) (string, error) {
	return getControlPlaneVersionWithClient(versionHTTPClient, url, bearerToken)
}

func getControlPlaneVersionWithClient(client *http.Client, url, bearerToken string) (string, error) {
	versionURL := strings.TrimRight(url, "/") + versionPath
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, versionURL, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create GET request: %w", err)
	}
	if bearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+bearerToken)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to send GET request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GET %s returned unexpected status: %s", versionURL, resp.Status)
	}

	var versionResponse struct {
		Version string `json:"version"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&versionResponse); err != nil {
		return "", fmt.Errorf("failed to decode control plane version response from %s: %w", versionURL, err)
	}
	if versionResponse.Version == "" {
		return "", fmt.Errorf("control plane version response from %s is empty", versionURL)
	}
	return versionResponse.Version, nil
}

func compareVersions(controlPlaneVersion, clusterVersion string) error {
	if (strings.HasPrefix(controlPlaneVersion, "0.0.0")) || (strings.HasPrefix(clusterVersion, "0.0.0")) {
		// in case of development version
		return nil
	}

	cpVer, err := semver.NewVersion(controlPlaneVersion)
	if err != nil {
		return fmt.Errorf("failed to parse control plane version: %w", err)
	}
	clusterVer, err := semver.NewVersion(clusterVersion)
	if err != nil {
		return fmt.Errorf("failed to parse cluster version: %w", err)
	}

	if clusterVer.Major() > cpVer.Major() || (clusterVer.Major() == cpVer.Major() && clusterVer.Minor() > cpVer.Minor()) {
		return fmt.Errorf(
			"cluster version (%s) is greater than control plane version (%s) (major.minor): "+
				"upgrade the control plane first",
			clusterVersion, controlPlaneVersion,
		)
	}
	return nil
}
