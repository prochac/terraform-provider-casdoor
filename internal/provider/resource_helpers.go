// Copyright (c) HashiCorp, Inc.

package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// sdkError checks the (bool, error) result from Casdoor SDK calls and adds
// appropriate diagnostics. Returns true if an error was recorded (caller
// should return early).
func sdkError(diags *diag.Diagnostics, ok bool, err error, msg string) bool {
	if err != nil {
		diags.AddError(
			fmt.Sprintf("Error %s", msg),
			err.Error(),
		)
		return true
	}

	if !ok {
		diags.AddError(
			fmt.Sprintf("Error %s", msg),
			fmt.Sprintf("Casdoor returned failure when %s", msg),
		)
		return true
	}

	return false
}

// notEmptyString rejects a configured empty string.
type notEmptyString struct{}

func (notEmptyString) Description(context.Context) string {
	return "value must not be empty"
}

func (v notEmptyString) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v notEmptyString) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if !req.ConfigValue.IsNull() && !req.ConfigValue.IsUnknown() && req.ConfigValue.ValueString() == "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Attribute Value",
			fmt.Sprintf("Attribute %s %s. Use null to leave it unset.", req.Path, v.Description(ctx)))
	}
}

// isConfigured reports whether a planned optional attribute has a value to send
// to Casdoor. Attributes added after a release have no Default, so that state
// written by the older provider does not plan a reset of a value set outside
// Terraform: an attribute left out of the configuration is unknown on create,
// null when the state predates it, and otherwise has the prior value.
func isConfigured(value attr.Value) bool {
	return !value.IsNull() && !value.IsUnknown()
}

// maskedSecret is what Casdoor returns instead of a secret. In an update it
// means that the secret is unchanged.
const maskedSecret = "***"

// secretDescription ends the description of attributes with secretDefault.
const secretDescription = "Casdoor does not return it, so a change made outside Terraform does not show in the plan. " +
	"One set outside Terraform is kept while this is omitted. " +
	"An empty string clears it, and so does removing a configured one."

// secretDefault plans an optional secret that the configuration leaves out.
//
// The state holds null for a secret the server has and Terraform does not know,
// such as one set in the Casdoor console or on an imported object. It stays
// null, which makes the update keep the secret. Anything else is planned empty,
// so removing a secret from the configuration clears it. An explicitly empty
// secret differs from null, so that the plan shows it clearing the server's.
type secretDefault struct{}

func (secretDefault) Description(context.Context) string {
	return "keeps a secret set outside Terraform"
}

func (m secretDefault) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (secretDefault) PlanModifyString(_ context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if !req.ConfigValue.IsNull() {
		return
	}

	if !req.State.Raw.IsNull() && req.StateValue.IsNull() {
		resp.PlanValue = types.StringNull()
	} else {
		resp.PlanValue = types.StringValue("")
	}
}

// readSecret returns the state of a secret that Casdoor may have masked: the
// value in the state, or null if the server has one that the state lacks.
func readSecret(state types.String, server string) types.String {
	if server != maskedSecret {
		return types.StringValue(server)
	}
	if state.ValueString() == "" || state.ValueString() == maskedSecret {
		return types.StringNull()
	}

	return state
}

// secretToSDK returns the secret to send for a planned one, given the state
// before the update and the possibly masked secret the server has.
func secretToSDK(server string, plan, state types.String) string {
	if !isConfigured(plan) {
		return server
	}
	// The state was not refreshed since the secret was set outside Terraform,
	// so the plan could not show that it would be cleared.
	if plan.ValueString() == "" && plan.Equal(state) && server == maskedSecret {
		return server
	}

	return plan.ValueString()
}

// itemsByKey holds the entries of a nested list that the server has, by their
// natural key. Updates build the planned entries on top of them, because
// Casdoor replaces the list and would reset the fields without an attribute.
type itemsByKey[T any] map[string][]*T

func newItemsByKey[T any](items []*T, key func(*T) string) itemsByKey[T] {
	m := make(itemsByKey[T], len(items))
	for _, item := range items {
		if item != nil {
			m[key(item)] = append(m[key(item)], item)
		}
	}

	return m
}

// take returns a copy of the server's entry with the key, or an empty entry if
// it has none. Entries with the same key are handed out in their order.
func (m itemsByKey[T]) take(key string) *T {
	item := new(T)
	if items := m[key]; len(items) > 0 {
		*item = *items[0]
		m[key] = items[1:]
	}

	return item
}

// resolveStringList returns a planned optional list as it must be stored after
// an apply: the server's list when it was not configured, else as planned.
func resolveStringList(ctx context.Context, plan types.List, server []string) (types.List, diag.Diagnostics) {
	if plan.IsUnknown() {
		return stringListFromSDK(ctx, server)
	}

	return plan, nil
}

// readStringList converts the server's list for an attribute whose empty and
// null lists mean different things: null leaves the server's list alone, while
// a configured empty list clears it and has to stay empty in the state.
func readStringList(ctx context.Context, state types.List, server []string) (types.List, diag.Diagnostics) {
	if len(server) == 0 && !state.IsNull() {
		return types.ListValueMust(types.StringType, []attr.Value{}), nil
	}

	return stringListFromSDK(ctx, server)
}

// stringListToSDK extracts a []string from a types.List. Returns nil if the
// list is null or unknown.
func stringListToSDK(ctx context.Context, list types.List) ([]string, diag.Diagnostics) {
	if list.IsNull() || list.IsUnknown() {
		return nil, nil
	}

	var result []string
	diags := list.ElementsAs(ctx, &result, false)

	return result, diags
}

// stringListFromSDK converts a []string to a types.List. Returns
// types.ListNull if the slice is nil or empty.
func stringListFromSDK(ctx context.Context, slice []string) (types.List, diag.Diagnostics) {
	if len(slice) == 0 {
		return types.ListNull(types.StringType), nil
	}

	return types.ListValueFrom(ctx, types.StringType, slice)
}
