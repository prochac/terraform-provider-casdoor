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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &PricingResource{}
	_ resource.ResourceWithConfigure   = &PricingResource{}
	_ resource.ResourceWithImportState = &PricingResource{}
)

type PricingResource struct {
	client *casdoorsdk.Client
}

type PricingResourceModel struct {
	ID            types.String `tfsdk:"id"`
	Owner         types.String `tfsdk:"owner"`
	Name          types.String `tfsdk:"name"`
	CreatedTime   types.String `tfsdk:"created_time"`
	DisplayName   types.String `tfsdk:"display_name"`
	Description   types.String `tfsdk:"description"`
	Plans         types.List   `tfsdk:"plans"`
	IsEnabled     types.Bool   `tfsdk:"is_enabled"`
	IsInviteOnly  types.Bool   `tfsdk:"is_invite_only"`
	Users         types.List   `tfsdk:"users"`
	TrialDuration types.Int64  `tfsdk:"trial_duration"`
	Application   types.String `tfsdk:"application"`
}

func NewPricingResource() resource.Resource {
	return &PricingResource{}
}

func (r *PricingResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_pricing"
}

func (r *PricingResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Casdoor pricing configuration for SaaS products.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The ID of the pricing in the format 'owner/name'.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"owner": schema.StringAttribute{
				Description: "The organization that owns this pricing.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Description: "The unique name of the pricing.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"created_time": schema.StringAttribute{
				Description: "The time when the pricing was created.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"display_name": schema.StringAttribute{
				Description: "The display name of the pricing.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"description": schema.StringAttribute{
				Description: "The description of the pricing.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"plans": schema.ListAttribute{
				Description: "List of plan names included in this pricing.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				PlanModifiers: []planmodifier.List{
					listplanmodifier.UseStateForUnknown(),
				},
			},
			"is_enabled": schema.BoolAttribute{
				Description: "Whether the pricing is enabled.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
			},
			"is_invite_only": schema.BoolAttribute{
				Description: "Whether the pricing is limited to invited users (Casdoor 4.x). Invited users are listed in `users`; when that list is empty, the pricing is open to all users of the owner organization.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"users": schema.ListAttribute{
				Description: "Names of the users allowed to see and buy an invite-only pricing (Casdoor 4.x).",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				PlanModifiers: []planmodifier.List{
					listplanmodifier.UseStateForUnknown(),
				},
			},
			"trial_duration": schema.Int64Attribute{
				Description: "The trial duration in days.",
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(0),
			},
			"application": schema.StringAttribute{
				Description: "The application this pricing is for.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
		},
	}
}

func (r *PricingResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// pricingPlanToSDK applies a PricingResourceModel onto pricing, leaving fields
// the provider does not manage untouched. Update passes the pricing fetched
// from the server, because Casdoor overwrites every column on update.
func pricingPlanToSDK(ctx context.Context, pricing *casdoorsdk.Pricing, plan PricingResourceModel, createdTime string) diag.Diagnostics {
	plans, diags := stringListToSDK(ctx, plan.Plans)
	if diags.HasError() {
		return diags
	}

	users, d := stringListToSDK(ctx, plan.Users)
	diags.Append(d...)
	if diags.HasError() {
		return diags
	}

	pricing.Owner = plan.Owner.ValueString()
	pricing.Name = plan.Name.ValueString()
	pricing.CreatedTime = createdTime
	pricing.DisplayName = plan.DisplayName.ValueString()
	pricing.Description = plan.Description.ValueString()
	pricing.Plans = plans
	pricing.IsEnabled = plan.IsEnabled.ValueBool()
	if isConfigured(plan.IsInviteOnly) {
		pricing.IsInviteOnly = plan.IsInviteOnly.ValueBool()
	}
	if isConfigured(plan.Users) {
		pricing.Users = users
	}
	pricing.TrialDuration = int(plan.TrialDuration.ValueInt64())
	pricing.Application = plan.Application.ValueString()

	return diags
}

// resolveUnconfiguredPricing sets the plan's unknown optional attributes, the
// ones left out of the configuration, to what the server has.
func resolveUnconfiguredPricing(ctx context.Context, plan *PricingResourceModel, pricing *casdoorsdk.Pricing) diag.Diagnostics {
	if plan.IsInviteOnly.IsUnknown() {
		plan.IsInviteOnly = types.BoolValue(pricing.IsInviteOnly)
	}

	var diags diag.Diagnostics
	plan.Users, diags = resolveStringList(ctx, plan.Users, pricing.Users)

	return diags
}

func (r *PricingResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan PricingResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	createdTime := plan.CreatedTime.ValueString()
	if createdTime == "" {
		createdTime = time.Now().UTC().Format(time.RFC3339)
	}

	pricing := &casdoorsdk.Pricing{}
	diags := pricingPlanToSDK(ctx, pricing, plan, createdTime)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	ok, err := r.client.AddPricing(pricing)
	if sdkError(&resp.Diagnostics, ok, err, fmt.Sprintf("creating pricing %q", plan.Name.ValueString())) {
		return
	}

	// Read back the pricing to get server-generated values.
	createdPricing, err := r.client.GetPricing(plan.Owner.ValueString() + "/" + plan.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Pricing",
			fmt.Sprintf("Could not read pricing %q after creation: %s", plan.Name.ValueString(), err),
		)
		return
	}

	if createdPricing == nil {
		resp.Diagnostics.AddError(
			"Error Reading Pricing",
			fmt.Sprintf("Pricing %q not found after creation", plan.Name.ValueString()),
		)
		return
	}

	plan.CreatedTime = types.StringValue(createdPricing.CreatedTime)
	plansList, _ := types.ListValueFrom(ctx, types.StringType, createdPricing.Plans)
	plan.Plans = plansList
	resp.Diagnostics.Append(resolveUnconfiguredPricing(ctx, &plan, createdPricing)...)

	plan.ID = types.StringValue(plan.Owner.ValueString() + "/" + plan.Name.ValueString())
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *PricingResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state PricingResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	pricing, err := r.client.GetPricing(state.Owner.ValueString() + "/" + state.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Pricing",
			fmt.Sprintf("Could not read pricing %q: %s", state.Name.ValueString(), err),
		)
		return
	}

	if pricing == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	state.ID = types.StringValue(pricing.Owner + "/" + pricing.Name)
	state.Owner = types.StringValue(pricing.Owner)
	state.Name = types.StringValue(pricing.Name)
	state.CreatedTime = types.StringValue(pricing.CreatedTime)
	state.DisplayName = types.StringValue(pricing.DisplayName)
	state.Description = types.StringValue(pricing.Description)
	state.IsEnabled = types.BoolValue(pricing.IsEnabled)
	state.IsInviteOnly = types.BoolValue(pricing.IsInviteOnly)
	state.TrialDuration = types.Int64Value(int64(pricing.TrialDuration))
	state.Application = types.StringValue(pricing.Application)

	plansList, _ := types.ListValueFrom(ctx, types.StringType, pricing.Plans)
	state.Plans = plansList
	var diags diag.Diagnostics
	state.Users, diags = readStringList(ctx, state.Users, pricing.Users)
	resp.Diagnostics.Append(diags...)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *PricingResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan PricingResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := plan.Owner.ValueString() + "/" + plan.Name.ValueString()
	pricing, err := r.client.GetPricing(id)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Pricing",
			fmt.Sprintf("Could not read pricing %q before update: %s", id, err),
		)
		return
	}
	if pricing == nil {
		resp.Diagnostics.AddError(
			"Error Reading Pricing",
			fmt.Sprintf("Pricing %q not found before update", id),
		)
		return
	}

	diags := pricingPlanToSDK(ctx, pricing, plan, plan.CreatedTime.ValueString())
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	ok, err := r.client.UpdatePricing(pricing)
	if sdkError(&resp.Diagnostics, ok, err, fmt.Sprintf("updating pricing %q", plan.Name.ValueString())) {
		return
	}

	resp.Diagnostics.Append(resolveUnconfiguredPricing(ctx, &plan, pricing)...)

	plan.ID = types.StringValue(plan.Owner.ValueString() + "/" + plan.Name.ValueString())
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *PricingResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state PricingResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	pricing := &casdoorsdk.Pricing{
		Owner: state.Owner.ValueString(),
		Name:  state.Name.ValueString(),
	}

	ok, err := r.client.DeletePricing(pricing)
	if sdkError(&resp.Diagnostics, ok, err, fmt.Sprintf("deleting pricing %q", state.Name.ValueString())) {
		return
	}
}

func (r *PricingResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importStateOwnerName(ctx, req, resp)
}
