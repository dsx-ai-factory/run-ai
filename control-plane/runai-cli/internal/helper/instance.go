/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package helper

import (
	"errors"

	token "github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/auth"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/cmdtxn"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/internal/helper/validators"
	"github.com/dsx-ai-factory/run-ai/control-plane/runai-cli/pkg/config"
	"github.com/spf13/cobra"
)

func InitInstance(cmd *cobra.Command) error {
	return initInstance(cmd, true)
}

func InitControlPlaneInstance(cmd *cobra.Command) error {
	return initInstance(cmd, false)
}

func initInstance(cmd *cobra.Command, requireClusterDomain bool) error {
	instance := config.GetInstance()
	txn := instance.GetTxn()
	if txn == nil {
		return errors.New("transaction is nil")
	}
	cmdHelper := Cmd{}
	cmdHelper.AddValidation(validators.NewCpValidator(instance.GetConfigValue(config.ControlPlaneUrl)))
	if requireClusterDomain {
		cmdHelper.AddValidation(validators.NewClusterValidator(instance.GetConfigValue(config.ClusterDomain)))
	}

	if msg, err := cmdHelper.Check(); err != nil {
		return cmdtxn.CmdErrorValidationMessage(cmd, msg, err)
	}

	tokenStr, err := token.GetToken(txn.GetCtx())
	if err != nil {
		return err
	}
	instance.SetToken(tokenStr)

	return nil
}
