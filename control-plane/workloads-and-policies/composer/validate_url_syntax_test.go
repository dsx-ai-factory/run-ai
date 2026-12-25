/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package composer

import (
	"testing"

	"github.com/dsx-ai-factory/run-ai/runai-application-packages/convutils"
	"github.com/stretchr/testify/require"
)

func TestValidateUrlSyntax_Domain(t *testing.T) {
	require.Nil(t, ValidateUrlSyntax(convutils.Ref("http://example.com/path"), false))
}

func TestValidateUrlSyntax_DomainWithPort(t *testing.T) {
	require.Nil(t, ValidateUrlSyntax(convutils.Ref("http://example.com:8080"), false))
}

func TestValidateUrlSyntax_IPv4WithPort(t *testing.T) {
	require.Nil(t, ValidateUrlSyntax(convutils.Ref("http://10.0.0.1:8080"), false))
}

func TestValidateUrlSyntax_IPv6Literal(t *testing.T) {
	require.Nil(t, ValidateUrlSyntax(convutils.Ref("http://[2600:1f18::1]"), false))
}

func TestValidateUrlSyntax_IPv6LiteralWithPort(t *testing.T) {
	require.Nil(t, ValidateUrlSyntax(convutils.Ref("http://[2600:1f18::1]:8080/path"), false))
}

func TestValidateUrlSyntax_SingleLabelHostRejected(t *testing.T) {
	require.NotNil(t, ValidateUrlSyntax(convutils.Ref("http://localhost"), false))
}
