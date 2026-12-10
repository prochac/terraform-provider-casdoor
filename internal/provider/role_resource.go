// Copyright (c) HashiCorp, Inc.

package provider

import (
	"context"
	"fmt"
	"time"

	"github.com/casdoor/casdoor-go-sdk/casdoorsdk"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &RoleResource{}
	_ resource.ResourceWithConfigure   = &RoleResource{}
	_ resource.ResourceWithImportState = &RoleResource{}
)

type RoleResource struct {
	client *casdoorsdk.Client
}

type RoleResourceModel struct {
	ID          types.String `tfsdk:"id"`
	Owner       types.String `tfsdk:"owner"`
	Name        types.String `tfsdk:"name"`
	CreatedTime types.String `tfsdk:"created_time"`
	DisplayName types.String `tfsdk:"display_name"`
	Description types.String `tfsdk:"description"`
	Users       types.List   `tfsdk:"users"`
	Groups      types.List   `tfsdk:"groups"`
	Roles       types.List   `tfsdk:"roles"`
	Domains     types.List   `tfsdk:"domains"`
	IsEnabled   types.Bool   `tfsdk:"is_enabled"`
}

func NewRoleResource() resource.Resource {
	return &RoleResource{}
}

func (r *RoleResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_role"
}

func (r *RoleResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Casdoor role.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The ID of the role in the format 'owner/name'.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"owner": schema.StringAttribute{
				Description: "The organization that owns this role.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Description: "The unique name of the role.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"created_time": schema.StringAttribute{
				Description: "The time when the role was created.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"display_name": schema.StringAttribute{
				Description: "The display name of the role.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"description": schema.StringAttribute{
				Description: "A description of the role.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"users": schema.ListAttribute{
				Description: "List of users assigned to this role (format: 'organization/username').",
				Optional:    true,
				ElementType: types.StringType,
			},
			"groups": schema.ListAttribute{
				Description: "List of groups assigned to this role.",
				Optional:    true,
				ElementType: types.StringType,
			},
			"roles": schema.ListAttribute{
				Description: "List of sub-roles (for role hierarchy).",
				Optional:    true,
				ElementType: types.StringType,
			},
			"domains": schema.ListAttribute{
				Description: "List of domains where this role applies.",
				Optional:    true,
				ElementType: types.StringType,
			},
			"is_enabled": schema.BoolAttribute{
				Description: "Whether the role is enabled.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
			},
		},
	}
}

func (r *RoleResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*casdoorsdk.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *casdoorsdk.Client, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	r.client = client
}

// rolePlanToSDK applies a RoleResourceModel onto role, leaving fields the
// provider does not manage untouched. Update passes the role fetched from the
// server, because Casdoor overwrites every column on update.
func rolePlanToSDK(ctx context.Context, role *casdoorsdk.Role, plan RoleResourceModel, createdTime string) diag.Diagnostics {
	var diags diag.Diagnostics

	users, d := stringListToSDK(ctx, plan.Users)
	diags.Append(d...)
	groups, d := stringListToSDK(ctx, plan.Groups)
	diags.Append(d...)
	roles, d := stringListToSDK(ctx, plan.Roles)
	diags.Append(d...)
	domains, d := stringListToSDK(ctx, plan.Domains)
	diags.Append(d...)

	role.Owner = plan.Owner.ValueString()
	role.Name = plan.Name.ValueString()
	role.CreatedTime = createdTime
	role.DisplayName = plan.DisplayName.ValueString()
	role.Description = plan.Description.ValueString()
	role.Users = users
	role.Groups = groups
	role.Roles = roles
	role.Domains = domains
	role.IsEnabled = plan.IsEnabled.ValueBool()

	return diags
}

func (r *RoleResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan RoleResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	createdTime := plan.CreatedTime.ValueString()
	if createdTime == "" {
		createdTime = time.Now().UTC().Format(time.RFC3339)
	}

	role := &casdoorsdk.Role{}
	diags := rolePlanToSDK(ctx, role, plan, createdTime)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	ok, err := r.client.AddRole(role)
	if sdkError(&resp.Diagnostics, ok, err, fmt.Sprintf("creating role %q", plan.Name.ValueString())) {
		return
	}

	// Read back the role to get server-generated values like CreatedTime.
	createdRole, err := r.client.GetRole(plan.Owner.ValueString() + "/" + plan.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Role",
			fmt.Sprintf("Could not read role %q after creation: %s", plan.Name.ValueString(), err),
		)
		return
	}

	if createdRole != nil {
		plan.CreatedTime = types.StringValue(createdRole.CreatedTime)
	}

	// Set list values to null if empty.
	plan.Users, diags = stringListState(ctx, plan.Users, role.Users)
	resp.Diagnostics.Append(diags...)
	plan.Groups, diags = stringListState(ctx, plan.Groups, role.Groups)
	resp.Diagnostics.Append(diags...)
	plan.Roles, diags = stringListState(ctx, plan.Roles, role.Roles)
	resp.Diagnostics.Append(diags...)
	plan.Domains, diags = stringListState(ctx, plan.Domains, role.Domains)
	resp.Diagnostics.Append(diags...)

	plan.ID = types.StringValue(plan.Owner.ValueString() + "/" + plan.Name.ValueString())
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *RoleResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state RoleResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	role, err := r.client.GetRole(state.Owner.ValueString() + "/" + state.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Role",
			fmt.Sprintf("Could not read role %q: %s", state.Name.ValueString(), err),
		)
		return
	}

	if role == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	state.ID = types.StringValue(role.Owner + "/" + role.Name)
	state.Owner = types.StringValue(role.Owner)
	state.Name = types.StringValue(role.Name)
	state.DisplayName = types.StringValue(role.DisplayName)
	state.Description = types.StringValue(role.Description)
	state.CreatedTime = types.StringValue(role.CreatedTime)
	state.IsEnabled = types.BoolValue(role.IsEnabled)

	var diags diag.Diagnostics

	state.Users, diags = stringListState(ctx, state.Users, role.Users)
	resp.Diagnostics.Append(diags...)
	state.Groups, diags = stringListState(ctx, state.Groups, role.Groups)
	resp.Diagnostics.Append(diags...)
	state.Roles, diags = stringListState(ctx, state.Roles, role.Roles)
	resp.Diagnostics.Append(diags...)
	state.Domains, diags = stringListState(ctx, state.Domains, role.Domains)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *RoleResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan RoleResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := plan.Owner.ValueString() + "/" + plan.Name.ValueString()
	role, err := r.client.GetRole(id)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Role",
			fmt.Sprintf("Could not read role %q before update: %s", id, err),
		)
		return
	}
	if role == nil {
		resp.Diagnostics.AddError(
			"Error Reading Role",
			fmt.Sprintf("Role %q not found before update", id),
		)
		return
	}

	diags := rolePlanToSDK(ctx, role, plan, plan.CreatedTime.ValueString())
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	ok, err := r.client.UpdateRole(role)
	if sdkError(&resp.Diagnostics, ok, err, fmt.Sprintf("updating role %q", plan.Name.ValueString())) {
		return
	}

	// Set list values to null if empty.
	plan.Users, diags = stringListState(ctx, plan.Users, role.Users)
	resp.Diagnostics.Append(diags...)
	plan.Groups, diags = stringListState(ctx, plan.Groups, role.Groups)
	resp.Diagnostics.Append(diags...)
	plan.Roles, diags = stringListState(ctx, plan.Roles, role.Roles)
	resp.Diagnostics.Append(diags...)
	plan.Domains, diags = stringListState(ctx, plan.Domains, role.Domains)
	resp.Diagnostics.Append(diags...)

	plan.ID = types.StringValue(plan.Owner.ValueString() + "/" + plan.Name.ValueString())
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *RoleResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state RoleResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	role := &casdoorsdk.Role{
		Owner: state.Owner.ValueString(),
		Name:  state.Name.ValueString(),
	}

	ok, err := r.client.DeleteRole(role)
	if sdkError(&resp.Diagnostics, ok, err, fmt.Sprintf("deleting role %q", state.Name.ValueString())) {
		return
	}
}

func (r *RoleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importStateOwnerName(ctx, req, resp)
}
