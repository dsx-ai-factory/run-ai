/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package reconcile

import (
	"context"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/reconcile/issue"
	"knative.dev/pkg/logging"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type State struct {
	pluginIssueMap        map[string][]issue.Issue
	controllerIssues      []issue.Issue
	attachedResourceApply *AttachedResourceApply
}

// AttachedResourceApply is the outcome of applying the attached resource during this reconcile.
type AttachedResourceApply struct {
	Err error
}

func New() *State {
	return &State{pluginIssueMap: make(map[string][]issue.Issue)}
}

func (s *State) SetAttachedResourceApply(err error) {
	s.attachedResourceApply = &AttachedResourceApply{Err: err}
}

// AttachedResourceApply returns nil when this reconcile stopped before applying the attached resource.
func (s *State) AttachedResourceApply() *AttachedResourceApply {
	return s.attachedResourceApply
}

func (s *State) AddControllerIssue(object client.Object, err error, isCritical bool, description string, group issue.Group) {
	s.controllerIssues = append(s.controllerIssues, *issue.New(object, err, isCritical, description, group))
}

func (s *State) AddPluginIssue(ctx context.Context, reporter Reporter, object client.Object, err error, isCritical bool, description string, group issue.Group) error {
	if err == nil {
		logging.FromContext(ctx).Warn("Ignoring nil error for plugin issue")
		return nil
	}

	_, ok := s.pluginIssueMap[reporter.Name()]
	if !ok {
		s.pluginIssueMap[reporter.Name()] = make([]issue.Issue, 0)
	}

	s.pluginIssueMap[reporter.Name()] = append(s.pluginIssueMap[reporter.Name()], *issue.New(object, err, isCritical, description, group))
	return err
}

func (s *State) PluginIssues(reporter Reporter) []issue.Issue {
	return s.pluginIssueMap[reporter.Name()]
}

func (s *State) Issues() []issue.Issue {
	issues := make([]issue.Issue, 0)
	issues = append(issues, s.controllerIssues...)
	for _, plugin := range s.pluginIssueMap {
		issues = append(issues, plugin...)
	}
	return issues
}

func (s *State) PluginsMap() map[string][]issue.Issue {
	return s.pluginIssueMap
}

func (s *State) Controller() []issue.Issue {
	return s.controllerIssues
}

func (s *State) HasCriticalControllerIssues() bool {
	for _, i := range s.controllerIssues {
		if i.IsCritical {
			return true
		}
	}
	return false
}
