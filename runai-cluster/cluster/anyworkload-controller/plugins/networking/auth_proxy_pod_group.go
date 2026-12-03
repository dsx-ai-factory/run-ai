/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package networking

import (
	"context"
	"errors"
	"fmt"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	dromosv1alpha1 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/api/v1alpha1"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/workload-common/project"
	commonconstants "github.com/dsx-ai-factory/run-ai/runai-cluster/common/constants"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	// skipPodGrouperAnnotation makes the scheduler's pod-grouper ignore a Pod, so
	// the Pod joins the PodGroup named by its pod-group-name annotation instead of
	// the PodGroup the pod-grouper builds for the Pod's top owner.
	skipPodGrouperAnnotation = "kai.scheduler/skip-podgrouper"

	authProxyPodGroupDescription = "auth proxy pod group"
)

var (
	// podGroupGVK is the scheduler's PodGroup. The plugin handles it as
	// unstructured: a typed read through the manager client would start a
	// cluster-wide PodGroup informer for the few PodGroups the plugin owns.
	podGroupGVK = schema.GroupVersionKind{Group: "scheduling.run.ai", Version: "v2alpha2", Kind: "PodGroup"}

	leaderWorkerSetGroupKind = schema.GroupKind{Group: constants.LwsGroup, Kind: constants.LwsKind}

	// leaderPodTemplatePaths are the fields a LeaderWorkerSet builds its leader
	// Pod from, in the order it uses them: the worker template is the leader
	// template when no leader template is set.
	leaderPodTemplatePaths = [][]string{
		{"spec", "leaderWorkerTemplate", "leaderTemplate"},
		{"spec", "leaderWorkerTemplate", "workerTemplate"},
	}

	errAuthProxyQueueNotFound = errors.New("queue not found")
)

// needsAuthProxyPodGroup reports whether the auth proxy owned by owner needs a
// PodGroup of its own. The pod-grouper puts a Pod into the PodGroup of its top
// owner, and the PodGroup of a LeaderWorkerSet has subgroups for the leader and
// worker Pods only, so the scheduler never places the proxy Pod.
func needsAuthProxyPodGroup(owner client.Object) bool {
	return owner.GetObjectKind().GroupVersionKind().GroupKind() == leaderWorkerSetGroupKind
}

// getAuthProxyPodGroupName names the PodGroup after its auth proxy. The proxy
// name is unique per proxy in the namespace and at most 63 characters, and it
// cannot collide with the pod-grouper's own "pg-<owner>-<uid>" names.
func getAuthProxyPodGroupName(authProxyName string) string {
	return authProxyName
}

func newAuthProxyPodGroup(namespace, authProxyName string) *unstructured.Unstructured {
	podGroup := &unstructured.Unstructured{}
	podGroup.SetGroupVersionKind(podGroupGVK)
	podGroup.SetNamespace(namespace)
	podGroup.SetName(getAuthProxyPodGroupName(authProxyName))
	return podGroup
}

// authProxyPriorityClassName resolves the priority class of the auth proxy
// PodGroup in the order the pod-grouper uses for the workload's own PodGroups:
// the owner's label, then the label and the priority class of the leader Pod
// template. A LeaderWorkerSet that sets its priority only in the Pod template
// would otherwise get a proxy at the scheduler's default priority, which can be
// preempted before the workload it fronts.
func authProxyPriorityClassName(owner client.Object) (string, error) {
	if priorityClassName := owner.GetLabels()[constants.LabelPriorityClassName]; priorityClassName != "" {
		return priorityClassName, nil
	}
	template, err := leaderPodTemplate(owner)
	if err != nil || template == nil {
		return "", err
	}
	priorityClassName, _, err := unstructured.NestedString(
		template, "metadata", "labels", constants.LabelPriorityClassName,
	)
	if err != nil {
		return "", fmt.Errorf("read the priority label of the leader Pod template of %s: %w", owner.GetName(), err)
	}
	if priorityClassName != "" {
		return priorityClassName, nil
	}
	priorityClassName, _, err = unstructured.NestedString(template, "spec", "priorityClassName")
	if err != nil {
		return "", fmt.Errorf("read the priority class of the leader Pod template of %s: %w", owner.GetName(), err)
	}
	return priorityClassName, nil
}

// leaderPodTemplate returns the Pod template the owner builds its leader Pod
// from, or nil when the owner has none.
func leaderPodTemplate(owner client.Object) (map[string]any, error) {
	workload, ok := owner.(*unstructured.Unstructured)
	if !ok {
		return nil, nil
	}
	for _, templatePath := range leaderPodTemplatePaths {
		template, found, err := unstructured.NestedMap(workload.Object, templatePath...)
		if err != nil {
			return nil, fmt.Errorf("read the leader Pod template of %s: %w", owner.GetName(), err)
		}
		if found {
			return template, nil
		}
	}
	return nil, nil
}

// authProxyPodGroupQueue resolves the queue of the auth proxy PodGroup. A new
// PodGroup starts in the project queue the namespace is labeled with. The
// scheduler's pod-group-assigner then assigns the PodGroup to a node pool and
// moves it to the project's queue in that node pool, so an existing PodGroup
// keeps the queue it has, as the pod-grouper does for the PodGroups it builds.
// Applying the project queue again would undo the assignment on every
// reconcile, and the scheduler of that node pool would not schedule the Pod.
func authProxyPodGroupQueue(
	ctx context.Context,
	namespace, authProxyName string,
	k8sClient client.Client,
) (string, error) {
	live := newAuthProxyPodGroup(namespace, authProxyName)
	err := k8sClient.Get(ctx, client.ObjectKeyFromObject(live), live)
	if err != nil && !apierrors.IsNotFound(err) {
		return "", fmt.Errorf("read pod group %s/%s: %w", namespace, live.GetName(), err)
	}
	if err == nil {
		assignedQueue, _, err := unstructured.NestedString(live.Object, "spec", "queue")
		if err != nil {
			return "", fmt.Errorf("read the queue of pod group %s/%s: %w", namespace, live.GetName(), err)
		}
		if assignedQueue != "" {
			return assignedQueue, nil
		}
	}

	queue, err := project.ProjectNameOfNamespace(ctx, k8sClient, namespace)
	if err != nil {
		return "", fmt.Errorf("read the queue of namespace %s: %w", namespace, err)
	}
	if queue == "" {
		return "", fmt.Errorf("%w: namespace %s has no %s label",
			errAuthProxyQueueNotFound, namespace, constants.RunaiQueueLabel)
	}
	return queue, nil
}

// buildAuthProxyPodGroup builds the PodGroup the auth proxy Pod is scheduled
// with. The queue is resolved by authProxyPodGroupQueue and the priority class
// by authProxyPriorityClassName. Preemptibility comes from the owner's label,
// the first place the pod-grouper reads it from.
func buildAuthProxyPodGroup(
	ctx context.Context,
	runner *dromosv1alpha1.WorkloadRunner,
	owner client.Object,
	authProxyName string,
	k8sClient client.Client,
) (*unstructured.Unstructured, error) {
	queue, err := authProxyPodGroupQueue(ctx, runner.Namespace, authProxyName, k8sClient)
	if err != nil {
		return nil, err
	}

	spec := map[string]any{
		"minMember": int64(1),
		"queue":     queue,
	}
	priorityClassName, err := authProxyPriorityClassName(owner)
	if err != nil {
		return nil, err
	}
	if priorityClassName != "" {
		spec["priorityClassName"] = priorityClassName
	}
	if preemptibility := owner.GetLabels()[constants.LabelPreemptibilityName]; preemptibility != "" {
		spec["preemptibility"] = preemptibility
	}

	podGroup := newAuthProxyPodGroup(runner.Namespace, authProxyName)
	podGroup.Object["spec"] = spec
	return podGroup, nil
}

// joinAuthProxyPodGroup makes the auth proxy Pods join podGroupName.
func joinAuthProxyPodGroup(deployment *appsv1.Deployment, podGroupName string) {
	if deployment.Spec.Template.Annotations == nil {
		deployment.Spec.Template.Annotations = map[string]string{}
	}
	deployment.Spec.Template.Annotations[skipPodGrouperAnnotation] = "true"
	deployment.Spec.Template.Annotations[commonconstants.PodGroupAnnotationForPod] = podGroupName
}

// followLeaderNodePools makes the auth proxy Pods request the node pools the
// leader Pods request. The proxy Pod is the only Pod of its PodGroup, so the
// scheduler's pod-group-assigner picks the node pool and the queue of the
// PodGroup from what this Pod requests. Without a request the proxy goes to
// the project's default node pools while the workload runs in another one.
//
// A Pod requests node pools with the node pools annotation, the node pool label
// or required node affinity terms keyed by each pool's own node label. Those
// terms cannot be told apart from the workload's other terms without reading
// the NodePool objects, so the required node affinity is copied whole. The
// tolerations are copied with it: the nodes the leader is limited to can carry
// taints that only the leader's tolerations allow.
func followLeaderNodePools(deployment *appsv1.Deployment, owner client.Object) error {
	leader, err := leaderPodTemplate(owner)
	if err != nil || leader == nil {
		return err
	}
	template := &deployment.Spec.Template

	nodePools, _, err := unstructured.NestedString(leader, "metadata", "annotations", commonconstants.AnnotationNodepools)
	if err != nil {
		return fmt.Errorf("read the node pools annotation of the leader Pod template of %s: %w", owner.GetName(), err)
	}
	if nodePools != "" {
		if template.Annotations == nil {
			template.Annotations = map[string]string{}
		}
		template.Annotations[commonconstants.AnnotationNodepools] = nodePools
	}

	nodePool, _, err := unstructured.NestedString(leader, "metadata", "labels", constants.NodePoolNameLabel)
	if err != nil {
		return fmt.Errorf("read the node pool label of the leader Pod template of %s: %w", owner.GetName(), err)
	}
	if nodePool != "" {
		if template.Labels == nil {
			template.Labels = map[string]string{}
		}
		template.Labels[constants.NodePoolNameLabel] = nodePool
	}

	required, found, err := unstructured.NestedMap(
		leader, "spec", "affinity", "nodeAffinity", "requiredDuringSchedulingIgnoredDuringExecution",
	)
	if err != nil {
		return fmt.Errorf("read the node affinity of the leader Pod template of %s: %w", owner.GetName(), err)
	}
	if found {
		nodeSelector := &corev1.NodeSelector{}
		if err := runtime.DefaultUnstructuredConverter.FromUnstructured(required, nodeSelector); err != nil {
			return fmt.Errorf("convert the node affinity of the leader Pod template of %s: %w", owner.GetName(), err)
		}
		template.Spec.Affinity = &corev1.Affinity{
			NodeAffinity: &corev1.NodeAffinity{RequiredDuringSchedulingIgnoredDuringExecution: nodeSelector},
		}
	}

	tolerations, found, err := unstructured.NestedSlice(leader, "spec", "tolerations")
	if err != nil {
		return fmt.Errorf("read the tolerations of the leader Pod template of %s: %w", owner.GetName(), err)
	}
	if found {
		leaderSpec := &corev1.PodSpec{}
		err := runtime.DefaultUnstructuredConverter.FromUnstructured(map[string]any{"tolerations": tolerations}, leaderSpec)
		if err != nil {
			return fmt.Errorf("convert the tolerations of the leader Pod template of %s: %w", owner.GetName(), err)
		}
		template.Spec.Tolerations = leaderSpec.Tolerations
	}
	return nil
}

func (p *Plugin) applyAuthProxyPodGroup(
	ctx context.Context,
	runner *dromosv1alpha1.WorkloadRunner,
	owner client.Object,
	podGroup *unstructured.Unstructured,
	k8sClient client.Client,
) error {
	err := p.setOwnerAndApply(ctx, runner, k8sClient, owner, podGroup, authProxyPodGroupDescription)
	if errors.Is(err, errOwnershipEventDrivenWait) {
		// The plugin does not watch PodGroups, so no event follows a create or
		// apply race on one. Report it as operational to get an ordinary retry.
		return fmt.Errorf("%w: %w", errOwnershipOperational, err)
	}
	return err
}
