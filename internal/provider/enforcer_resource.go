// Copyright (c) HashiCorp, Inc.

package provider

import (
	"context"
	"fmt"
	"time"

	"github.com/casdoor/casdoor-go-sdk/casdoorsdk"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &EnforcerResource{}
	_ resource.ResourceWithConfigure   = &EnforcerResource{}
	_ resource.ResourceWithImportState = &EnforcerResource{}
)

type EnforcerResource struct {
	client *casdoorsdk.Client
}

type EnforcerResourceModel struct {
	ID          types.String `tfsdk:"id"`
	Owner       types.String `tfsdk:"owner"`
	Name        types.String `tfsdk:"name"`
	CreatedTime types.String `tfsdk:"created_time"`
	UpdatedTime types.String `tfsdk:"updated_time"`
	ModelCfg    types.Map    `tfsdk:"model_cfg"`
	DisplayName types.String `tfsdk:"display_name"`
	Description types.String `tfsdk:"description"`
	Model       types.String `tfsdk:"model"`
	Adapter     types.String `tfsdk:"adapter"`
}

func NewEnforcerResource() resource.Resource {
	return &EnforcerResource{}
}

func (r *EnforcerResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_enforcer"
}

func (r *EnforcerResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Casdoor Casbin enforcer.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The ID of the enforcer in the format 'owner/name'.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"owner": schema.StringAttribute{
				Description: "The organization that owns this enforcer.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Description: "The unique name of the enforcer.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"created_time": schema.StringAttribute{
				Description: "The time when the enforcer was created.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"updated_time": schema.StringAttribute{
				Description: "The time when the enforcer was last updated.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"display_name": schema.StringAttribute{
				Description: "The display name of the enforcer.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"description": schema.StringAttribute{
				Description: "A description of the enforcer.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"model": schema.StringAttribute{
				Description: "The Casbin model name to use (format: 'organization/model-name').",
				Required:    true,
			},
			"adapter": schema.StringAttribute{
				Description: "The Casbin adapter name to use (format: 'organization/adapter-name').",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"model_cfg": schema.MapAttribute{
				Description: "The model configuration key-value pairs.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Default:     mapdefault.StaticValue(types.MapValueMust(types.StringType, map[string]attr.Value{})),
			},
		},
	}
}

func (r *EnforcerResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// enforcerPlanToSDK applies an EnforcerResourceModel onto enforcer, leaving
// fields the provider does not manage untouched. Update passes the enforcer
// fetched from the server, because Casdoor overwrites every column on update.
func enforcerPlanToSDK(ctx context.Context, enforcer *casdoorsdk.Enforcer, plan EnforcerResourceModel, createdTime, updatedTime string) diag.Diagnostics {
	var diags diag.Diagnostics

	var modelCfg map[string]string
	if !plan.ModelCfg.IsNull() {
		modelCfg = make(map[string]string)
		diags.Append(plan.ModelCfg.ElementsAs(ctx, &modelCfg, false)...)
		if diags.HasError() {
			return diags
		}
	}

	enforcer.Owner = plan.Owner.ValueString()
	enforcer.Name = plan.Name.ValueString()
	enforcer.CreatedTime = createdTime
	enforcer.UpdatedTime = updatedTime
	enforcer.DisplayName = plan.DisplayName.ValueString()
	enforcer.Description = plan.Description.ValueString()
	enforcer.Model = plan.Model.ValueString()
	enforcer.Adapter = plan.Adapter.ValueString()
	enforcer.ModelCfg = modelCfg

	return diags
}

func (r *EnforcerResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan EnforcerResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	createdTime := plan.CreatedTime.ValueString()
	if createdTime == "" {
		createdTime = time.Now().UTC().Format(time.RFC3339)
	}

	enforcer := &casdoorsdk.Enforcer{}
	diags := enforcerPlanToSDK(ctx, enforcer, plan, createdTime, "")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	ok, err := r.client.AddEnforcer(enforcer)
	if sdkError(&resp.Diagnostics, ok, err, fmt.Sprintf("creating enforcer %q", plan.Name.ValueString())) {
		return
	}

	// Read back the enforcer to get server-generated values.
	createdEnforcer, err := r.client.GetEnforcer(plan.Owner.ValueString() + "/" + plan.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Enforcer",
			fmt.Sprintf("Could not read enforcer %q after creation: %s", plan.Name.ValueString(), err),
		)
		return
	}

	if createdEnforcer == nil {
		resp.Diagnostics.AddError(
			"Error Reading Enforcer",
			fmt.Sprintf("Enforcer %q not found after creation", plan.Name.ValueString()),
		)
		return
	}

	plan.CreatedTime = types.StringValue(createdEnforcer.CreatedTime)
	plan.UpdatedTime = types.StringValue(createdEnforcer.UpdatedTime)
	if len(createdEnforcer.ModelCfg) > 0 {
		modelCfgMap, diags := types.MapValueFrom(ctx, types.StringType, createdEnforcer.ModelCfg)
		resp.Diagnostics.Append(diags...)
		plan.ModelCfg = modelCfgMap
	} else {
		plan.ModelCfg = types.MapValueMust(types.StringType, map[string]attr.Value{})
	}

	plan.ID = types.StringValue(plan.Owner.ValueString() + "/" + plan.Name.ValueString())
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *EnforcerResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state EnforcerResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	enforcer, err := r.client.GetEnforcer(state.Owner.ValueString() + "/" + state.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Enforcer",
			fmt.Sprintf("Could not read enforcer %q: %s", state.Name.ValueString(), err),
		)
		return
	}

	if enforcer == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	state.ID = types.StringValue(enforcer.Owner + "/" + enforcer.Name)
	state.Owner = types.StringValue(enforcer.Owner)
	state.Name = types.StringValue(enforcer.Name)
	state.DisplayName = types.StringValue(enforcer.DisplayName)
	state.Description = types.StringValue(enforcer.Description)
	state.Model = types.StringValue(enforcer.Model)
	state.Adapter = types.StringValue(enforcer.Adapter)

	state.CreatedTime = types.StringValue(enforcer.CreatedTime)
	state.UpdatedTime = types.StringValue(enforcer.UpdatedTime)

	if len(enforcer.ModelCfg) > 0 {
		modelCfgMap, diags := types.MapValueFrom(ctx, types.StringType, enforcer.ModelCfg)
		resp.Diagnostics.Append(diags...)
		state.ModelCfg = modelCfgMap
	} else {
		state.ModelCfg = types.MapValueMust(types.StringType, map[string]attr.Value{})
	}

	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *EnforcerResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan EnforcerResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := plan.Owner.ValueString() + "/" + plan.Name.ValueString()
	enforcer, err := r.client.GetEnforcer(id)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Enforcer",
			fmt.Sprintf("Could not read enforcer %q before update: %s", id, err),
		)
		return
	}
	if enforcer == nil {
		resp.Diagnostics.AddError(
			"Error Reading Enforcer",
			fmt.Sprintf("Enforcer %q not found before update", id),
		)
		return
	}

	diags := enforcerPlanToSDK(ctx, enforcer, plan, plan.CreatedTime.ValueString(), plan.UpdatedTime.ValueString())
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	ok, err := r.client.UpdateEnforcer(enforcer)
	if sdkError(&resp.Diagnostics, ok, err, fmt.Sprintf("updating enforcer %q", plan.Name.ValueString())) {
		return
	}

	// Read back to get server-updated fields.
	updatedEnforcer, err := r.client.GetEnforcer(plan.Owner.ValueString() + "/" + plan.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Enforcer",
			fmt.Sprintf("Could not read enforcer %q after update: %s", plan.Name.ValueString(), err),
		)
		return
	}
	if updatedEnforcer == nil {
		resp.Diagnostics.AddError(
			"Error Reading Enforcer",
			fmt.Sprintf("Enforcer %q not found after update", plan.Name.ValueString()),
		)
		return
	}

	plan.ID = types.StringValue(plan.Owner.ValueString() + "/" + plan.Name.ValueString())
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *EnforcerResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state EnforcerResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	enforcer := &casdoorsdk.Enforcer{
		Owner: state.Owner.ValueString(),
		Name:  state.Name.ValueString(),
	}

	ok, err := r.client.DeleteEnforcer(enforcer)
	if sdkError(&resp.Diagnostics, ok, err, fmt.Sprintf("deleting enforcer %q", state.Name.ValueString())) {
		return
	}
}

func (r *EnforcerResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importStateOwnerName(ctx, req, resp)
}
