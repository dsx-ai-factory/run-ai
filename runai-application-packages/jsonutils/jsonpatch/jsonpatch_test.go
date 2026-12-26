/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package jsonpatch

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBytes_SingleReplaceOperation(t *testing.T) {
	patch := NewPatch()
	patch.AddOperations(NewReplaceOperation("/metadata/finalizers", []string{"runai/finalizer"}))

	raw, err := patch.Bytes()

	require.NoError(t, err)
	require.JSONEq(t, `[{"op":"replace","path":"/metadata/finalizers","value":["runai/finalizer"]}]`, string(raw))
}

func TestBytes_MultipleOperationsInOneArray(t *testing.T) {
	patch := NewPatch()
	patch.AddOperations(NewReplaceOperation("/data/tls.crt", "cert"))
	patch.AddOperations(NewReplaceOperation("/data/tls.key", "key"))

	raw, err := patch.Bytes()

	require.NoError(t, err)
	require.JSONEq(t, `[{"op":"replace","path":"/data/tls.crt","value":"cert"},{"op":"replace","path":"/data/tls.key","value":"key"}]`, string(raw))
}

func TestBytes_ByteSliceValueIsBase64Encoded(t *testing.T) {
	patch := NewPatch()
	patch.AddOperations(NewReplaceOperation("/data/tls.key", []byte{0, 1, 2, 255}))

	raw, err := patch.Bytes()

	require.NoError(t, err)
	require.JSONEq(t, `[{"op":"replace","path":"/data/tls.key","value":"AAEC/w=="}]`, string(raw))
}
