// Copyright (c) HashiCorp, Inc.

package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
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
	"One set outside Terraform is kept as long as this is not changed. " +
	"Changing it to an empty string clears it, and so does removing a configured one."

// privateSecrets is the key of secretRecord in the private state.
const privateSecrets = "secrets"

// secretRecord is what the state cannot tell about the secrets that Casdoor
// masks. State written by v0.1.0 has none.
type secretRecord struct {
	// Omitted lists the secrets the configuration left out in the last apply or
	// import. The state has "" for them if the server had none, as it has for
	// one configured as "".
	Omitted []string `json:"omitted"`
	// Unmanaged lists the secrets that are "" in the state although the server
	// has one.
	Unmanaged []string `json:"unmanaged"`
}

// privateState is the provider's private data of a resource.
type privateState interface {
	GetKey(ctx context.Context, key string) ([]byte, diag.Diagnostics)
	SetKey(ctx context.Context, key string, value []byte) diag.Diagnostics
}

func getPrivate(ctx context.Context, private privateState, key string, value any) (bool, diag.Diagnostics) {
	data, diags := private.GetKey(ctx, key)
	if len(data) == 0 {
		return false, diags
	}
	if err := json.Unmarshal(data, value); err != nil {
		diags.AddError("Error Reading Private State", err.Error())
	}

	return true, diags
}

func setPrivate(ctx context.Context, private privateState, key string, value any) diag.Diagnostics {
	data, err := json.Marshal(value)
	if err != nil {
		return diag.Diagnostics{diag.NewErrorDiagnostic("Error Writing Private State", err.Error())}
	}

	return private.SetKey(ctx, key, data)
}

// secretDefault plans an optional secret that the configuration leaves out.
//
// The state holds null for a secret the server has and Terraform does not know,
// such as one set in the Casdoor console or on an imported object. It stays
// null, which makes the update keep the secret. Anything else is planned empty,
// so removing a secret from the configuration clears it.
type secretDefault struct {
	// required is set if Casdoor does not accept an empty secret.
	required bool
}

func (secretDefault) Description(context.Context) string {
	return "keeps a secret set outside Terraform"
}

func (m secretDefault) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m secretDefault) PlanModifyString(ctx context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if !req.ConfigValue.IsNull() {
		if req.State.Raw.IsNull() || req.ConfigValue.IsUnknown() || req.ConfigValue.ValueString() != "" {
			return
		}
		// Null means that the server has a secret, see secretReader. Terraform
		// hides the change from null to "", so the plan would not say what it
		// clears.
		if req.StateValue.IsNull() {
			var id types.String
			resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("id"), &id)...)
			resp.Diagnostics.Append(clearedSecret(req.Path, req.Path.String(), id.ValueString(), m.required))

			return
		}
		if req.StateValue.ValueString() != "" {
			return
		}

		var record secretRecord
		_, diags := getPrivate(ctx, req.Private, privateSecrets, &record)
		resp.Diagnostics.Append(diags...)
		if slices.Contains(record.Unmanaged, req.Path.String()) {
			resp.Diagnostics.Append(unmanagedSecret(req.Path))
		}

		return
	}

	if !req.State.Raw.IsNull() && req.StateValue.IsNull() {
		resp.PlanValue = types.StringNull()
	} else {
		resp.PlanValue = types.StringValue("")
	}
}

// clearedSecret warns that applying an empty secret clears the one Casdoor has.
// The summary names the secret, because Terraform shows only the first of
// several warnings with the same summary.
func clearedSecret(p path.Path, attribute, id string, required bool) diag.Diagnostic {
	effect := "Applying this plan clears it."
	if required {
		effect = "Casdoor does not accept an empty one, so applying this plan fails."
	}

	return diag.NewAttributeWarningDiagnostic(p, fmt.Sprintf("Empty %s Replaces the Secret of %q", attribute, id),
		fmt.Sprintf("Casdoor has a value for %s of %q that Terraform does not know, while it is empty in the configuration. %s "+
			"To keep the secret, leave %s out of the configuration.", attribute, id, effect, p))
}

// unmanagedSecret warns about a secret that is configured as "", while the
// server has one that Terraform did not set.
func unmanagedSecret(p path.Path) diag.Diagnostic {
	return diag.NewAttributeWarningDiagnostic(p, "Secret Not Managed by Terraform",
		fmt.Sprintf("%s is empty in the configuration, but Casdoor has a value that was set outside Terraform. It is kept. "+
			"Remove the attribute to leave the secret to Casdoor. To clear it, apply any other value first and then the empty one.", p))
}

// secretReader reads the secrets of a resource that Casdoor may have masked.
type secretReader struct {
	prior, record secretRecord
	// known is false for state written by v0.1.0.
	known bool
}

func newSecretReader(ctx context.Context, private privateState) (*secretReader, diag.Diagnostics) {
	r := &secretReader{}
	var diags diag.Diagnostics
	r.known, diags = getPrivate(ctx, private, privateSecrets, &r.prior)
	r.record.Omitted = r.prior.Omitted

	return r, diags
}

// read returns the state of the secret of an attribute: the value in the state,
// or null if the server has one that the configuration left out. One that was
// configured as "" stays so. v0.1.0 did not tell the two apart, and an upgrade
// must not plan to clear a secret.
func (r *secretReader) read(attribute string, state types.String, server string) types.String {
	if server != maskedSecret {
		if state.IsNull() {
			r.record.Omitted = append(r.record.Omitted, attribute)
		}

		return types.StringValue(server)
	}
	if state.IsNull() {
		return state
	}
	// v0.1.0 wrote the mask of some attributes to the state.
	if value := state.ValueString(); value != "" && value != maskedSecret {
		return state
	}
	if slices.Contains(r.prior.Omitted, attribute) {
		return types.StringNull()
	}
	r.record.Unmanaged = append(r.record.Unmanaged, attribute)

	return types.StringValue("")
}

func (r *secretReader) save(ctx context.Context, private privateState) diag.Diagnostics {
	return setPrivate(ctx, private, privateSecrets, r.record)
}

// recordSecrets saves which secrets the applied configuration leaves out.
func recordSecrets(ctx context.Context, private privateState, config tfsdk.Config, attributes ...string) diag.Diagnostics {
	var diags diag.Diagnostics
	var record secretRecord
	for _, attribute := range attributes {
		var value types.String
		diags.Append(config.GetAttribute(ctx, path.Root(attribute), &value)...)
		if value.IsNull() {
			record.Omitted = append(record.Omitted, attribute)
		}
	}
	diags.Append(setPrivate(ctx, private, privateSecrets, record)...)

	return diags
}

// secretToSDK returns the secret to send for a planned one, given the state
// before the update and the possibly masked secret the server has.
func secretToSDK(server string, plan, state types.String) string {
	if !isConfigured(plan) {
		return server
	}
	// Nothing changed, but the server has a secret set outside Terraform.
	if plan.ValueString() == "" && plan.Equal(state) && server == maskedSecret {
		return server
	}

	return plan.ValueString()
}

// listItems helps to update a nested list. Casdoor replaces the whole list, so
// the planned entries are built on top of those the server has, which keeps the
// fields without an attribute.
type listItems[T any] struct {
	// current holds the server's entries and planned counts the planned ones,
	// both by their natural key.
	current map[string][]*T
	planned map[string]int
	// shared says that the fields without an attribute belong to the key rather
	// than to the entry, so a second entry with the key gets them as well.
	shared bool
}

func newListItems[T any](current []*T, key func(*T) string, planned []string, shared bool) listItems[T] {
	l := listItems[T]{current: make(map[string][]*T), planned: make(map[string]int), shared: shared}
	for _, item := range current {
		if item != nil {
			l.current[key(item)] = append(l.current[key(item)], item)
		}
	}
	for _, key := range planned {
		l.planned[key]++
	}

	return l
}

// build returns the entry with the key after set assigned the planned fields.
// Several entries with one key cannot be told apart, so they keep only what all
// of the server's entries with the key agree on.
func (l listItems[T]) build(key string, set func(*T)) *T {
	item := new(T)
	set(item)

	current := l.current[key]
	if len(current) == 0 || l.planned[key] > len(current) && !l.shared {
		return item
	}
	var result T
	for i, c := range current {
		candidate := *c
		set(&candidate)
		if i > 0 && !reflect.DeepEqual(candidate, result) {
			return item
		}
		result = candidate
	}

	return &result
}

// warnDuplicateNames warns that an update may reset fields of entries with the
// same name, see listItems. The fields are those without an attribute that the
// entries of the list have.
func warnDuplicateNames(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse, list, fields string) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() || req.Plan.Raw.Equal(req.State.Raw) {
		return
	}

	duplicates := make(map[string]bool)
	for _, get := range []func(context.Context, path.Path, any) diag.Diagnostics{req.State.GetAttribute, req.Plan.GetAttribute} {
		var items types.List
		resp.Diagnostics.Append(get(ctx, path.Root(list), &items)...)
		seen := make(map[string]bool)
		for _, item := range items.Elements() {
			object, ok := item.(types.Object)
			if !ok {
				continue
			}
			name, ok := object.Attributes()["name"].(types.String)
			if !ok || !isConfigured(name) {
				continue
			}
			if seen[name.ValueString()] {
				duplicates[name.ValueString()] = true
			}
			seen[name.ValueString()] = true
		}
	}

	if len(duplicates) > 0 {
		resp.Diagnostics.AddAttributeWarning(path.Root(list), "Duplicate Names",
			fmt.Sprintf("Entries with the same name cannot be told apart: %s. If their %s differ in Casdoor, this update resets them. "+
				"Check these settings in the Casdoor console afterwards.", strings.Join(slices.Sorted(maps.Keys(duplicates)), ", "), fields))
	}
}

// keepEmptyList returns the server's list, or the configured empty one if the
// server has none: a list converted from the SDK is null then, while Terraform
// expects the state to have what was planned.
func keepEmptyList(prior, server types.List) types.List {
	if server.IsNull() && !prior.IsNull() && !prior.IsUnknown() && len(prior.Elements()) == 0 {
		return prior
	}

	return server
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

// stringListState is stringListFromSDK for an attribute with the given plan or
// prior state, see keepEmptyList.
func stringListState(ctx context.Context, prior types.List, server []string) (types.List, diag.Diagnostics) {
	list, diags := stringListFromSDK(ctx, server)

	return keepEmptyList(prior, list), diags
}
