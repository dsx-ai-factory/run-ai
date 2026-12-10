/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package clients

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const ngcAPIOriginHost = "api.ngc.nvidia.com"

// newNGCHTTPClient leaves Transport unset so HTTPS_PROXY still applies.
// CheckRedirect replaces the client's default policy, including its hop limit.
func newNGCHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return fmt.Errorf("stopped after 10 redirects")
			}
			if err := validateNGCRequestURL(req.URL); err != nil {
				return fmt.Errorf("redirect blocked: %w", err)
			}
			return nil
		},
	}
}

func validateNGCRequestURL(u *url.URL) error {
	if u == nil || u.Scheme != "https" || u.User != nil {
		return fmt.Errorf("NGC request URL is not allowed")
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host != ngcAPIOriginHost {
		return fmt.Errorf("NGC request URL is not allowed")
	}
	if port := u.Port(); port != "" && port != "443" {
		return fmt.Errorf("NGC request URL is not allowed")
	}
	return nil
}
