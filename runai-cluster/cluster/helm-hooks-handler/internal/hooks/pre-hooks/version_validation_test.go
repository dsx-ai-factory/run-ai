/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package pre_hooks

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestCompareVersions(t *testing.T) {
	testCases := []struct {
		name                string
		controlPlaneVersion string
		clusterVersion      string
		wantErr             bool
		wantErrContains     string
	}{
		{name: "equal versions", controlPlaneVersion: "2.21.15", clusterVersion: "2.21.15"},
		{name: "cluster patch greater", controlPlaneVersion: "2.22.1", clusterVersion: "2.22.2"},
		{name: "control plane major greater", controlPlaneVersion: "3.0.0", clusterVersion: "2.23.0"},
		{name: "prerelease equal minor", controlPlaneVersion: "2.22.0-alpha", clusterVersion: "2.22.0-beta"},
		{
			name:                "build prerelease equal minor",
			controlPlaneVersion: "2.22.10000932-6002de9",
			clusterVersion:      "2.22.10001463-run-26838-222-9ffa636",
		},
		{
			name:                "cluster minor greater",
			controlPlaneVersion: "2.22.0",
			clusterVersion:      "2.23.0",
			wantErr:             true,
			wantErrContains:     "upgrade the control plane first",
		},
		{
			name:                "cluster major greater",
			controlPlaneVersion: "2.22.0",
			clusterVersion:      "3.0.0",
			wantErr:             true,
			wantErrContains:     "upgrade the control plane first",
		},
		{name: "development versions", controlPlaneVersion: "0.0.0-master-asda.3", clusterVersion: "0.0.0-master-asda.32"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := compareVersions(tc.controlPlaneVersion, tc.clusterVersion)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for control plane %s and cluster %s, got nil",
						tc.controlPlaneVersion, tc.clusterVersion)
				}
				if tc.wantErrContains != "" && !strings.Contains(err.Error(), tc.wantErrContains) {
					t.Errorf("error %q does not contain %q", err.Error(), tc.wantErrContains)
				}
				return
			}
			if err != nil {
				t.Errorf("expected no error for control plane %s and cluster %s, got: %v",
					tc.controlPlaneVersion, tc.clusterVersion, err)
			}
		})
	}
}

func TestGetControlPlaneVersion(t *testing.T) {
	if versionHTTPClient.Timeout != versionRequestTimeout || versionHTTPClient.Timeout <= 0 {
		t.Fatalf("expected versionHTTPClient.Timeout = %v, got %v", versionRequestTimeout, versionHTTPClient.Timeout)
	}

	testCases := []struct {
		name            string
		trailingSlash   bool
		bearerToken     string
		statusCode      int
		body            string
		wantVersion     string
		wantErr         bool
		wantErrContains []string
		checkErr        func(t *testing.T, err error)
	}{
		{
			name:        "200 valid version with bearer token",
			bearerToken: "test-token",
			statusCode:  http.StatusOK,
			body:        `{"version":"3.1.0"}`,
			wantVersion: "3.1.0",
		},
		{
			name:          "200 valid version without bearer token and trailing slash URL",
			trailingSlash: true,
			statusCode:    http.StatusOK,
			body:          `{"version":"3.0.5"}`,
			wantVersion:   "3.0.5",
		},
		{
			name:            "non-200 response includes URL and status",
			statusCode:      http.StatusServiceUnavailable,
			body:            `service unavailable`,
			wantErr:         true,
			wantErrContains: []string{versionPath, "503"},
		},
		{
			name:            "bad JSON includes URL and wraps syntax error",
			statusCode:      http.StatusOK,
			body:            `{not-valid-json`,
			wantErr:         true,
			wantErrContains: []string{versionPath},
			checkErr: func(t *testing.T, err error) {
				t.Helper()
				var syntaxErr *json.SyntaxError
				if !errors.As(err, &syntaxErr) {
					t.Errorf("expected wrapped *json.SyntaxError, got %T: %v", err, err)
				}
			},
		},
		{
			name:            "empty version field returns error with URL",
			statusCode:      http.StatusOK,
			body:            `{"version":""}`,
			wantErr:         true,
			wantErrContains: []string{versionPath, "empty"},
		},
		{
			name:            "missing version field returns error with URL",
			statusCode:      http.StatusOK,
			body:            `{}`,
			wantErr:         true,
			wantErrContains: []string{versionPath, "empty"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var gotPath, gotAuth string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				gotAuth = r.Header.Get("Authorization")
				w.WriteHeader(tc.statusCode)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()

			inputURL := server.URL
			if tc.trailingSlash {
				inputURL += "/"
			}

			got, err := getControlPlaneVersion(inputURL, tc.bearerToken)
			if gotPath != versionPath {
				t.Errorf("request path = %q, want %q", gotPath, versionPath)
			}
			wantAuth := ""
			if tc.bearerToken != "" {
				wantAuth = "Bearer " + tc.bearerToken
			}
			if gotAuth != wantAuth {
				t.Errorf("Authorization header = %q, want %q", gotAuth, wantAuth)
			}

			if !tc.wantErr {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if got != tc.wantVersion {
					t.Errorf("version = %q, want %q", got, tc.wantVersion)
				}
				return
			}

			if err == nil {
				t.Fatalf("expected error, got nil (version=%q)", got)
			}
			wantURL := server.URL + versionPath
			if count := strings.Count(err.Error(), wantURL); count != 1 {
				t.Errorf("expected error %q to include URL %q once, got %d occurrences", err.Error(), wantURL, count)
			}
			for _, sub := range tc.wantErrContains {
				if !strings.Contains(err.Error(), sub) {
					t.Errorf("error %q does not contain %q", err.Error(), sub)
				}
			}
			if tc.checkErr != nil {
				tc.checkErr(t, err)
			}
		})
	}
}

func TestGetControlPlaneVersionTransportErrors(t *testing.T) {
	t.Run("invalid URL wraps parse error and includes URL once", func(t *testing.T) {
		badURL := "://bad-url"
		_, err := getControlPlaneVersion(badURL, "")
		if err == nil {
			t.Fatal("expected error for invalid URL, got nil")
		}
		wantURL := badURL + versionPath
		if count := strings.Count(err.Error(), wantURL); count != 1 {
			t.Errorf("expected error %q to include URL %q once, got %d occurrences", err.Error(), wantURL, count)
		}
		var urlErr *url.Error
		if !errors.As(err, &urlErr) {
			t.Errorf("expected wrapped *url.Error, got %T: %v", err, err)
		}
	})

	t.Run("transport error includes URL once and wraps *url.Error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		closedURL := server.URL
		server.Close()

		_, err := getControlPlaneVersion(closedURL, "")
		if err == nil {
			t.Fatal("expected error against closed server, got nil")
		}
		wantURL := closedURL + versionPath
		if count := strings.Count(err.Error(), wantURL); count != 1 {
			t.Errorf("expected error %q to include URL %q once, got %d occurrences", err.Error(), wantURL, count)
		}
		var urlErr *url.Error
		if !errors.As(err, &urlErr) {
			t.Errorf("expected wrapped *url.Error, got %T: %v", err, err)
		}
	})

	t.Run("request times out when server blocks", func(t *testing.T) {
		done := make(chan struct{})
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-done:
			case <-r.Context().Done():
			}
		}))
		defer func() {
			close(done)
			server.Close()
		}()

		shortClient := &http.Client{Timeout: 50 * time.Millisecond}
		_, err := getControlPlaneVersionWithClient(shortClient, server.URL, "")
		if err == nil {
			t.Fatal("expected timeout error, got nil")
		}
		wantURL := server.URL + versionPath
		if count := strings.Count(err.Error(), wantURL); count != 1 {
			t.Errorf("expected error %q to include URL %q once, got %d occurrences", err.Error(), wantURL, count)
		}
		var urlErr *url.Error
		if !errors.As(err, &urlErr) || !urlErr.Timeout() {
			t.Errorf("expected wrapped timeout *url.Error, got %T: %v", err, err)
		}
	})
}
