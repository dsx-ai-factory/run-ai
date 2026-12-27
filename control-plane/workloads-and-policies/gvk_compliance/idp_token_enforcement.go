/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package gvk_compliance

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/dsx-ai-factory/run-ai/runai-application-packages/jsonutils/gojsonq"
	policyApi "github.com/dsx-ai-factory/run-ai/runai-clients/policy-service-client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx"
)

type UserGroupAttribute string

const (
	UIDAttribute                UserGroupAttribute = "uid"
	GIDAttribute                UserGroupAttribute = "gid"
	SupplementalGroupsAttribute UserGroupAttribute = "supplementalGroups"

	securityContextKey = "securityContext"
)

var idpTokenAttributes = map[UserGroupAttribute]struct {
	claim runaictx.ContextField
	field string
}{
	UIDAttribute:                {runaictx.CfUId, "runAsUser"},
	GIDAttribute:                {runaictx.CfGId, "runAsGroup"},
	SupplementalGroupsAttribute: {runaictx.CfSupplementalGroups, "supplementalGroups"},
}

// ParseIdPTokenSource reads the token attribute requested by a KeyValue rule.
// Custom formatters may already use fromIdpToken as a literal argument name.
func ParseIdPTokenSource(args map[string]any, builtin string) (UserGroupAttribute, error) {
	raw, found := args["fromIdpToken"]
	if !found || builtin != KeyValueBuiltin {
		return "", nil
	}
	if _, found := args["value"]; found {
		return "", errors.New("specify exactly one of value or fromIdpToken")
	}
	if len(args) != 1 {
		return "", errors.New("fromIdpToken cannot be combined with other formatter arguments")
	}
	name, _ := raw.(string)
	attribute := UserGroupAttribute(name)
	if _, valid := idpTokenAttributes[attribute]; !valid {
		return "", errors.New("fromIdpToken must be uid, gid or supplementalGroups")
	}
	return attribute, nil
}

// ValidateIdPTokenMapping checks that the attribute targets its matching security field.
// Policy Service checks this on save. Workload evaluation checks the mapping again
// because it can change after the policy is saved.
func ValidateIdPTokenMapping(attribute UserGroupAttribute, specRef string, hasArrayKey bool) error {
	path := securityContextKey + "." + idpTokenAttributes[attribute].field
	if specRef != path {
		return fmt.Errorf("fromIdpToken %q requires a mapping to %s", attribute, path)
	}
	// The IdP token supplies a value without a key to select an array entry.
	if hasArrayKey {
		return errors.New("fromIdpToken does not support keyed arrays")
	}
	return nil
}

// newIdPTokenEnforcement prepares a SET or DEFAULT for the resolved security field.
// A missing or unusable token value skips the action and any optional manifest
// paths needed only by that action.
func newIdPTokenEnforcement(ctx context.Context, rule *ResolvedRule, attribute UserGroupAttribute, overwrite bool) (Enforcement, *policyApi.Error) {
	formatter := rule.variation.GetFormatter()
	if err := ValidateIdPTokenMapping(attribute, rule.variation.GetSpecRef(), formatter.ArrayKey.Get() != nil); err != nil {
		return nil, idpTokenRuleError(rule.rule.Field, err.Error())
	}

	value, found := idpTokenValue(ctx, attribute, overwrite)
	if !found {
		return nil, nil
	}
	return &idpTokenEnforcement{
		securityContextField: idpTokenAttributes[attribute].field,
		tokenValue:           gojsonq.NormalizeNumbers(value),
		overwrite:            overwrite,
	}, nil
}

// idpTokenValue reads the authenticated request context and parses the selected
// attribute as a UID, GID, or list of supplemental group IDs.
func idpTokenValue(ctx context.Context, attribute UserGroupAttribute, allowEmptyGroups bool) (any, bool) {
	claim := runaictx.GetString(ctx, idpTokenAttributes[attribute].claim)
	if claim == nil || *claim == "" {
		return nil, false
	}
	if attribute != SupplementalGroupsAttribute {
		id, err := strconv.ParseInt(*claim, 10, 64)
		return id, err == nil
	}
	// Gateway Hub sends "[]" for an explicitly empty list. SET can use it to
	// clear the groups. DEFAULT skips the assignment.
	if *claim == "[]" {
		return []any{}, allowEmptyGroups
	}
	var ids []any
	for group := range strings.SplitSeq(*claim, ",") {
		if id, err := strconv.ParseInt(strings.TrimSpace(group), 10, 64); err == nil {
			ids = append(ids, id)
		}
	}
	return ids, len(ids) > 0
}

func idpTokenRuleError(field, message string) *policyApi.Error {
	return policyApi.NewError(http.StatusBadRequest, fmt.Sprintf("field %s: %s", field, message))
}

type idpTokenEnforcement struct {
	securityContextField string
	tokenValue           any
	overwrite            bool
}

// Exec writes the token value to the selected pod or container's security context.
// SET replaces the field. DEFAULT fills it when it is absent or null.
func (e *idpTokenEnforcement) Exec(fieldName string, _ *ResolvedRule, _ []any, value any) *policyApi.Error {
	if value == nil {
		return nil
	}
	selectedObject, ok := value.(map[string]any)
	if !ok || selectedObject == nil {
		return idpTokenRuleError(fieldName, "fromIdpToken requires a selector that matches an object")
	}
	securityContext, ok := selectedObject[securityContextKey].(map[string]any)
	if !ok && selectedObject[securityContextKey] != nil {
		return idpTokenRuleError(fieldName, "fromIdpToken requires securityContext to be an object")
	}
	if !e.overwrite && securityContext[e.securityContextField] != nil {
		return nil
	}

	e.writeSecurityContextField(selectedObject, securityContext)
	return nil
}

func (e *idpTokenEnforcement) writeSecurityContextField(selectedObject, existingSecurityContext map[string]any) {
	// An earlier rule may have assigned this security context to multiple objects.
	securityContext := make(map[string]any)
	maps.Copy(securityContext, existingSecurityContext)

	tokenValue := e.tokenValue
	if groups, ok := tokenValue.([]any); ok {
		tokenValue = slices.Clone(groups)
	}
	// Write runAsUser, runAsGroup, or supplementalGroups into the manifest.
	securityContext[e.securityContextField] = tokenValue
	selectedObject[securityContextKey] = securityContext
}
