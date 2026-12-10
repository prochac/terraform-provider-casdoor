// Copyright (c) HashiCorp, Inc.

package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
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
