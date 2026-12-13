/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package ftags

import (
	"testing"
)

type secretNested struct {
	Token string `mapstructure:"token" config:"secret"`
	Host  string `mapstructure:"host"`
}

type secretConf struct {
	Password string `mapstructure:"password" config:"secret"`
	Name     string `mapstructure:"name"`
	Nested   secretNested
	Ptr      *secretNested
}

func TestSecretTagsWalkerClearsSecretFields(t *testing.T) {
	conf := &secretConf{
		Password: "from-env",
		Name:     "name",
		Nested:   secretNested{Token: "from-env", Host: "host"},
		Ptr:      &secretNested{Token: "from-env", Host: "host"},
	}

	if err := NewSecretTagsWalker[any]().Walk(conf); err != nil {
		t.Fatalf("Walk: %v", err)
	}

	if conf.Password != "" || conf.Nested.Token != "" || conf.Ptr.Token != "" {
		t.Errorf("secret fields must be cleared: %+v, %+v", conf, conf.Ptr)
	}
	if conf.Name != "name" || conf.Nested.Host != "host" || conf.Ptr.Host != "host" {
		t.Errorf("fields that are not secrets must stay as they were: %+v, %+v", conf, conf.Ptr)
	}
}
