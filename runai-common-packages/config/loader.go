/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package config

import "github.com/spf13/viper"

type regularLoader struct {
	v *viper.Viper
}

func (l regularLoader) Load(_ *registryItem, target any) error {
	return l.v.Unmarshal(target)
}

type secretLoader struct {
	v      *viper.Viper
	walker FieldTagsWalker
}

func (l secretLoader) Load(item *registryItem, target any) error {
	if err := l.walker.Walk(item.item); err != nil {
		return err
	}
	return l.v.Unmarshal(target)
}

type overridesLoader struct {
	registry *registry
}

func (l overridesLoader) Load(item *registryItem, _ any) error {
	r := l.registry
	r.mu.RLock()
	existing, ok := r.items[item.rType]
	r.mu.RUnlock()
	if !ok || existing.overrides == nil {
		return nil
	}

	item.overrides = existing.overrides
	mergeOverridesRecursive(item.item, item.overrides)
	return nil
}

type buildFlagLoader struct {
	walker FieldTagsWalker
}

func (l buildFlagLoader) Load(item *registryItem, _ any) error {
	return l.walker.Walk(item.item)
}
