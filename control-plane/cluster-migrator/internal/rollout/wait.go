/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

// Package rollout keeps previous service revisions out of the migration window.
package rollout

import (
	"context"
	"fmt"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-migrator/config"
	core "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/wait"
	coreclient "k8s.io/client-go/kubernetes/typed/core/v1"
	"k8s.io/client-go/rest"
)

const nameLabel = "app.kubernetes.io/name"

// A Service TCP probe may reach either revision. Check both sets of pods in
// one list, including terminating pods that may still be finishing a write.
func WaitForWriters(ctx context.Context, conf *config.ConfigData) error {
	if conf.Namespace == "" || conf.Release == "" || conf.ClusterWriter == "" || conf.OrgUnitWriter == "" {
		return fmt.Errorf("missing namespace, release or scheduling writer names")
	}
	cfg, err := rest.InClusterConfig()
	if err != nil {
		return err
	}
	client, err := coreclient.NewForConfig(cfg)
	if err != nil {
		return err
	}
	selector := fmt.Sprintf("app.kubernetes.io/instance=%s,%s in (%s,%s)", conf.Release, nameLabel, conf.ClusterWriter, conf.OrgUnitWriter)
	return wait.PollUntilContextCancel(ctx, 2*time.Second, true, func(ctx context.Context) (bool, error) {
		pods, err := client.Pods(conf.Namespace).List(ctx, metav1.ListOptions{LabelSelector: selector})
		if err != nil {
			return false, fmt.Errorf("list writer pods: %w", err)
		}
		return ready(pods.Items, conf.ClusterWriter, conf.OrgUnitWriter), nil
	})
}

func ready(pods []core.Pod, cluster, org string) bool {
	var clusterReady, orgReady bool
	for i := range pods {
		p := &pods[i]
		if p.Status.Phase == core.PodSucceeded || p.Status.Phase == core.PodFailed {
			continue
		}
		if p.Labels["run.ai/scheduling-writer"] != "v2" {
			return false
		}
		if p.DeletionTimestamp != nil {
			continue
		}
		for _, c := range p.Status.Conditions {
			if c.Type == core.PodReady && c.Status == core.ConditionTrue {
				switch p.Labels[nameLabel] {
				case cluster:
					clusterReady = true
				case org:
					orgReady = true
				}
			}
		}
	}
	return clusterReady && orgReady
}
