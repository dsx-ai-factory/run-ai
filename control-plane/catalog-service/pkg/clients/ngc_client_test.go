/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package clients

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/catalog-service/pkg/constants"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type ngcTagsRoundTripper func(*http.Request) (*http.Response, error)

func (f ngcTagsRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestSendNgcTagsRequest(t *testing.T) {
	for _, tc := range []struct {
		name    string
		image   string
		apiKey  string
		wantURL string
	}{
		{
			name:    "authenticated team image",
			image:   "nim/nvidia/nemotron-3-super-120b-a12b",
			apiKey:  "<test-api-key>",
			wantURL: "https://api.ngc.nvidia.com/v2/org/nim/team/nvidia/repos/nemotron-3-super-120b-a12b/images",
		},
		{
			name:    "authenticated org image",
			image:   "nvidia/pytorch",
			apiKey:  "<test-api-key>",
			wantURL: "https://api.ngc.nvidia.com/v2/org/nvidia/repos/pytorch/images",
		},
		{
			name:    "guest team image",
			image:   "nim/nvidia/nemotron-3-super-120b-a12b",
			wantURL: "https://api.ngc.nvidia.com/v2/repos/nim/nvidia/nemotron-3-super-120b-a12b/images",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &ngcClient{httpClient: &http.Client{Transport: ngcTagsRoundTripper(func(req *http.Request) (*http.Response, error) {
				assert.Equal(t, http.MethodGet, req.Method)
				assert.Equal(t, tc.wantURL, req.URL.String())
				if tc.apiKey == "" {
					assert.Empty(t, req.Header.Get("Authorization"))
				} else {
					assert.Equal(t, "Bearer "+tc.apiKey, req.Header.Get("Authorization"))
				}
				response := httptest.NewRecorder()
				response.Header().Set("Content-Type", "application/json")
				_, err := response.WriteString(`{"images":[{"tag":"latest"},{"tag":"2.0.13"}],"requestStatus":{"statusCode":"SUCCESS"}}`)
				require.NoError(t, err)
				return response.Result(), nil
			})}}

			tags, err := client.sendNgcTagsRequest(context.Background(), tc.image, tc.apiKey)
			require.NoError(t, err)
			assert.Equal(t, []string{"latest", "2.0.13"}, tags)
		})
	}
}

func TestSendNgcImagesRequestSearchesImageIdentifierAndPaginates(t *testing.T) {
	var (
		mu      sync.Mutex
		queries []map[string]interface{}
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var query map[string]interface{}
		if err := json.Unmarshal([]byte(r.URL.Query().Get("q")), &query); err != nil {
			t.Errorf("decode query: %v", err)
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		mu.Lock()
		queries = append(queries, query)
		mu.Unlock()

		page := int(query["page"].(float64))
		resourceID := "nvidia/pytorch"
		if page == 1 {
			resourceID = "nvidia/pytorch-ltsb2"
		}
		_, err := fmt.Fprintf(w, `{
			"resultPageTotal": 2,
			"results": [{"resources": [{"resourceId": %q}, {"resourceId": %q}]}]
		}`, resourceID, resourceID)
		if err != nil {
			t.Errorf("write response: %v", err)
		}
	}))
	defer server.Close()

	client := registryTestClient(t, server)
	images, err := client.sendNgcImagesRequest(context.Background(), constants.NgcImagesBaseURL, "", "nvidia/pytorch", true)

	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"nvidia/pytorch", "nvidia/pytorch-ltsb2"}, images)
	require.Len(t, queries, 2)
	assert.Equal(t, float64(ngcImagesPageSize), queries[0]["pageSize"])
	assert.NotContains(t, queries[0], "query")

	filters := queries[0]["filters"].([]interface{})
	require.Len(t, filters, 3)
	assert.Equal(t, "isPublic", filters[0].(map[string]interface{})["field"])
	assert.Equal(t, "guestAccess", filters[1].(map[string]interface{})["field"])
	assert.Equal(t, "resourceId", filters[2].(map[string]interface{})["field"])
	assert.Equal(t, "nvidia/pytorch*", filters[2].(map[string]interface{})["value"])
	assert.Equal(t, float64(0), queries[0]["page"])
	assert.Equal(t, float64(1), queries[1]["page"])
}

func TestSendNgcImagesRequestForwardsTextSearch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var query map[string]interface{}
		if err := json.Unmarshal([]byte(r.URL.Query().Get("q")), &query); err != nil {
			t.Errorf("decode query: %v", err)
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		assert.Equal(t, "pytorch", query["query"])
		assert.NotContains(t, query, "filters")
		_, err := fmt.Fprint(w, `{
			"resultPageTotal": 1,
			"results": [{"resources": [{"resourceId": "nvidia/pytorch"}]}]
		}`)
		if err != nil {
			t.Errorf("write response: %v", err)
		}
	}))
	defer server.Close()

	client := registryTestClient(t, server)
	images, err := client.sendNgcImagesRequest(context.Background(), constants.NgcImagesBaseURL, "api-key", " pytorch ", false)

	require.NoError(t, err)
	assert.Equal(t, []string{"nvidia/pytorch"}, images)
}

func TestBuildImagesCacheKeyIncludesRegistryUrlAndSearch(t *testing.T) {
	assert.Equal(t, "ngc_images_registry-url_", buildImagesCacheKey("registry-url", ""))
	assert.Equal(t, "ngc_images_registry-url_nvidia/pytorch", buildImagesCacheKey("registry-url", " nvidia/pytorch "))
}

type rewriteHostTransport struct {
	base   http.RoundTripper
	target *url.URL
}

func (t rewriteHostTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	cloned := req.Clone(req.Context())
	cloned.URL.Scheme = t.target.Scheme
	cloned.URL.Host = t.target.Host
	cloned.Host = ""
	return t.base.RoundTrip(cloned)
}

func registryTestClient(t *testing.T, server *httptest.Server) *ngcClient {
	t.Helper()
	target, err := url.Parse(server.URL)
	require.NoError(t, err)
	return &ngcClient{httpClient: &http.Client{Transport: rewriteHostTransport{
		base:   server.Client().Transport,
		target: target,
	}}}
}

func TestNGCRequestURL(t *testing.T) {
	for _, rawURL := range []string{
		constants.NgcImagesBaseURL,
		constants.NgcGuestTagsBaseURL + "/nvidia/pytorch/images",
		constants.NgcAuthenticatedTagsBaseURL + "/nvidia/repos/pytorch/images",
		"https://API.NGC.NVIDIA.COM/v2/search",
		"https://api.ngc.nvidia.com:443/v2/search",
		"https://api.ngc.nvidia.com./v2/search",
		"HTTPS://api.ngc.nvidia.com/v2/search",
		"https://api.ngc.nvidia.com/v2/search?.evil.com",
		"https://api.ngc.nvidia.com/v2/search#@evil.com",
	} {
		t.Run(rawURL, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, rawURL, nil)
			require.NoError(t, err)
			require.NoError(t, validateNGCRequestURL(req.URL))
		})
	}
}

func TestNGCRequestURLRejectsOtherOrigins(t *testing.T) {
	for _, rawURL := range []string{
		"http://api.ngc.nvidia.com/v2/search",
		"https://api.ngc.nvidia.com:8443/v2/search",
		"https://api.ngc.nvidia.com.evil.com/v2/search",
		"https://evil.api.ngc.nvidia.com/v2/search",
		"https://evil.com/v2/search",
		"https://user:pass@api.ngc.nvidia.com/v2/search",
		"https://api.ngc.nvidia.com@evil.com/v2/search",
		"https://evil.com@api.ngc.nvidia.com/v2/search",
		"http://127.0.0.1/v2/search",
		"http://[::1]/",
		"http://[::ffff:127.0.0.1]/",
		"http://169.254.169.254/latest/meta-data",
		"https://10.1.2.3/v2/search",
		"https://registry.example/v2/search",
		"https://api.ngc.nvidia.com../v2/search",
		"https://api.ngc.nvid\u0456a.com/v2/search",
		"file:///etc/passwd",
		"https:///api.ngc.nvidia.com/v2",
		"https://api.ngc.nvidia.com%2e%2eevil.com/",
		"https://api.ngc.nvidia.com%00.evil.com/",
	} {
		t.Run(rawURL, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, rawURL, nil)
			if err != nil {
				return
			}
			require.Error(t, validateNGCRequestURL(req.URL))
		})
	}
}

func TestNGCRedirectStaysOnApprovedOrigin(t *testing.T) {
	client := newNGCHTTPClient(time.Second)
	first, err := http.NewRequest(http.MethodGet, constants.NgcImagesBaseURL, nil)
	require.NoError(t, err)

	for _, tc := range []struct {
		name    string
		rawURL  string
		wantErr bool
	}{
		{name: "same origin path", rawURL: constants.NgcAuthenticatedTagsBaseURL + "/nvidia/repos/pytorch/images"},
		{name: "explicit port", rawURL: "https://api.ngc.nvidia.com:443/v2/next"},
		{name: "metadata", rawURL: "https://169.254.169.254/latest/meta-data", wantErr: true},
		{name: "http same host", rawURL: "http://api.ngc.nvidia.com/v2/search", wantErr: true},
		{name: "suffix host", rawURL: "https://api.ngc.nvidia.com.evil.com/v2", wantErr: true},
		{name: "userinfo", rawURL: "https://evil.com@api.ngc.nvidia.com/v2", wantErr: true},
		{name: "other port", rawURL: "https://api.ngc.nvidia.com:8443/v2", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next, err := http.NewRequest(http.MethodGet, tc.rawURL, nil)
			require.NoError(t, err)
			err = client.CheckRedirect(next, []*http.Request{first})
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
		})
	}

	via := make([]*http.Request, 10)
	for i := range via {
		via[i] = first
	}
	require.Error(t, client.CheckRedirect(first, via))
}

func TestNGCClientDoesNotFollowCrossOriginRedirect(t *testing.T) {
	hits := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits == 1 {
			http.Redirect(w, r, "https://169.254.169.254/latest/meta-data", http.StatusFound)
			return
		}
		t.Errorf("followed redirect to %s", r.URL)
	}))
	t.Cleanup(server.Close)

	target, err := url.Parse(server.URL)
	require.NoError(t, err)
	base, ok := http.DefaultTransport.(*http.Transport)
	require.True(t, ok)
	transport := base.Clone()
	transport.Proxy = nil
	client := &ngcClient{httpClient: newNGCHTTPClient(2 * time.Second)}
	client.httpClient.Transport = rewriteHostTransport{base: transport, target: target}

	const apiKey = "secret-key"
	_, _, err = client.ngcGetRequest(context.Background(), constants.NgcImagesBaseURL, apiKey)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), apiKey)
	assert.Equal(t, 1, hits)
}

func TestNGCHTTPClientUsesHTTPSProxy(t *testing.T) {
	var gotMethod, gotHost string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotHost = r.Host
		http.Error(w, "stop", http.StatusBadGateway)
	}))
	t.Cleanup(proxy.Close)

	t.Setenv("HTTPS_PROXY", proxy.URL)
	t.Setenv("HTTP_PROXY", proxy.URL)
	t.Setenv("https_proxy", proxy.URL)
	t.Setenv("http_proxy", proxy.URL)
	t.Setenv("ALL_PROXY", "")
	t.Setenv("all_proxy", "")
	t.Setenv("NO_PROXY", "")
	t.Setenv("no_proxy", "")

	client := &ngcClient{httpClient: newNGCHTTPClient(2 * time.Second)}
	require.Nil(t, client.httpClient.Transport)
	_, _, err := client.ngcGetRequest(context.Background(), constants.NgcImagesBaseURL, "")
	require.Error(t, err)
	assert.Equal(t, http.MethodConnect, gotMethod)
	assert.Equal(t, ngcAPIOriginHost+":443", gotHost)
}

func TestNgcGetRequestRejectsUnapprovedOriginBeforeSend(t *testing.T) {
	const apiKey = "secret-key"
	client := &ngcClient{httpClient: &http.Client{Transport: ngcTagsRoundTripper(func(*http.Request) (*http.Response, error) {
		t.Fatal("request was sent")
		return nil, nil
	})}}
	for _, rawURL := range []string{
		"http://127.0.0.1/v2/search",
		"http://169.254.169.254/latest/meta-data",
		"https://api.ngc.nvidia.com.evil.com/v2/search",
		"https://evil.com@api.ngc.nvidia.com/v2/search",
		"http://api.ngc.nvidia.com/v2/search",
		"https://10.1.2.3/v2/search",
	} {
		t.Run(rawURL, func(t *testing.T) {
			_, _, err := client.ngcGetRequest(context.Background(), rawURL, apiKey)
			require.Error(t, err)
			assert.NotContains(t, err.Error(), apiKey)
			assert.NotContains(t, err.Error(), rawURL)
		})
	}
}

func TestNgcGetRequestOmitsUpstreamBody(t *testing.T) {
	const upstream = "upstream-secret-body"
	const apiKey = "secret-key"
	client := &ngcClient{httpClient: &http.Client{Transport: ngcTagsRoundTripper(func(req *http.Request) (*http.Response, error) {
		require.NoError(t, validateNGCRequestURL(req.URL))
		assert.Equal(t, "Bearer "+apiKey, req.Header.Get("Authorization"))
		response := httptest.NewRecorder()
		response.WriteHeader(http.StatusBadGateway)
		_, err := response.WriteString(upstream)
		require.NoError(t, err)
		return response.Result(), nil
	})}}

	_, status, err := client.ngcGetRequest(context.Background(), constants.NgcImagesBaseURL, apiKey)
	require.Error(t, err)
	assert.Equal(t, http.StatusBadGateway, status)
	assert.NotContains(t, err.Error(), upstream)
	assert.NotContains(t, err.Error(), apiKey)
}
