// Copyright (c) HashiCorp, Inc.

package provider

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/casdoor/casdoor-go-sdk/casdoorsdk"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/float64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	_ resource.Resource                = &OrganizationResource{}
	_ resource.ResourceWithConfigure   = &OrganizationResource{}
	_ resource.ResourceWithImportState = &OrganizationResource{}
	_ resource.ResourceWithModifyPlan  = &OrganizationResource{}
)

type OrganizationResource struct {
	client *casdoorsdk.Client
}

// AccountItemModel represents an account item configuration.
type AccountItemModel struct {
	Name       types.String `tfsdk:"name"`
	Visible    types.Bool   `tfsdk:"visible"`
	ViewRule   types.String `tfsdk:"view_rule"`
	ModifyRule types.String `tfsdk:"modify_rule"`
	Regex      types.String `tfsdk:"regex"`
}

// MfaItemModel represents an MFA item configuration.
type MfaItemModel struct {
	Name types.String `tfsdk:"name"`
	Rule types.String `tfsdk:"rule"`
}

// ThemeDataModel represents the theme configuration.
type ThemeDataModel struct {
	ThemeType    types.String `tfsdk:"theme_type"`
	ColorPrimary types.String `tfsdk:"color_primary"`
	BorderRadius types.Int64  `tfsdk:"border_radius"`
	IsCompact    types.Bool   `tfsdk:"is_compact"`
	IsEnabled    types.Bool   `tfsdk:"is_enabled"`
}

// AccountItemAttrTypes returns the attribute types for AccountItemModel.
func AccountItemAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"name":        types.StringType,
		"visible":     types.BoolType,
		"view_rule":   types.StringType,
		"modify_rule": types.StringType,
		"regex":       types.StringType,
	}
}

// accountItemsFromSDK converts SDK account items into a Terraform list. Casdoor
// populates a default set on create, so this value always comes from the server.
func accountItemsFromSDK(items []*casdoorsdk.AccountItem) (types.List, diag.Diagnostics) {
	var diags diag.Diagnostics

	objType := types.ObjectType{AttrTypes: AccountItemAttrTypes()}
	if len(items) == 0 {
		return types.ListNull(objType), diags
	}

	objList := make([]attr.Value, 0, len(items))
	for _, a := range items {
		obj, d := types.ObjectValue(AccountItemAttrTypes(), map[string]attr.Value{
			"name":        types.StringValue(a.Name),
			"visible":     types.BoolValue(a.Visible),
			"view_rule":   types.StringValue(a.ViewRule),
			"modify_rule": types.StringValue(a.ModifyRule),
			"regex":       types.StringValue(a.Regex),
		})
		diags.Append(d...)
		objList = append(objList, obj)
	}

	list, d := types.ListValue(objType, objList)
	diags.Append(d...)

	return list, diags
}

// MfaItemAttrTypes returns the attribute types for MfaItemModel.
func MfaItemAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"name": types.StringType,
		"rule": types.StringType,
	}
}

// ThemeDataAttrTypes returns the attribute types for ThemeDataModel.
func ThemeDataAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"theme_type":    types.StringType,
		"color_primary": types.StringType,
		"border_radius": types.Int64Type,
		"is_compact":    types.BoolType,
		"is_enabled":    types.BoolType,
	}
}

type OrganizationResourceModel struct {
	ID                     types.String  `tfsdk:"id"`
	Owner                  types.String  `tfsdk:"owner"`
	Name                   types.String  `tfsdk:"name"`
	CreatedTime            types.String  `tfsdk:"created_time"`
	DisplayName            types.String  `tfsdk:"display_name"`
	WebsiteURL             types.String  `tfsdk:"website_url"`
	Logo                   types.String  `tfsdk:"logo"`
	LogoDark               types.String  `tfsdk:"logo_dark"`
	Favicon                types.String  `tfsdk:"favicon"`
	HasPrivilegeConsent    types.Bool    `tfsdk:"has_privilege_consent"`
	PasswordType           types.String  `tfsdk:"password_type"`
	PasswordSalt           types.String  `tfsdk:"password_salt"`
	PasswordOptions        types.List    `tfsdk:"password_options"`
	PasswordObfuscatorType types.String  `tfsdk:"password_obfuscator_type"`
	PasswordObfuscatorKey  types.String  `tfsdk:"password_obfuscator_key"`
	PasswordExpireDays     types.Int64   `tfsdk:"password_expire_days"`
	CountryCodes           types.List    `tfsdk:"country_codes"`
	DefaultAvatar          types.String  `tfsdk:"default_avatar"`
	DefaultApplication     types.String  `tfsdk:"default_application"`
	UserTypes              types.List    `tfsdk:"user_types"`
	Tags                   types.List    `tfsdk:"tags"`
	Languages              types.List    `tfsdk:"languages"`
	ThemeData              types.Object  `tfsdk:"theme_data"`
	MasterPassword         types.String  `tfsdk:"master_password"`
	DefaultPassword        types.String  `tfsdk:"default_password"`
	MasterVerificationCode types.String  `tfsdk:"master_verification_code"`
	IPWhitelist            types.String  `tfsdk:"ip_whitelist"`
	InitScore              types.Int64   `tfsdk:"init_score"`
	EnableSoftDeletion     types.Bool    `tfsdk:"enable_soft_deletion"`
	IsProfilePublic        types.Bool    `tfsdk:"is_profile_public"`
	UseEmailAsUsername     types.Bool    `tfsdk:"use_email_as_username"`
	EnableTour             types.Bool    `tfsdk:"enable_tour"`
	DisableSignin          types.Bool    `tfsdk:"disable_signin"`
	IPRestriction          types.String  `tfsdk:"ip_restriction"`
	NavItems               types.List    `tfsdk:"nav_items"`
	UserNavItems           types.List    `tfsdk:"user_nav_items"`
	WidgetItems            types.List    `tfsdk:"widget_items"`
	MfaItems               types.List    `tfsdk:"mfa_items"`
	MfaRememberInHours     types.Int64   `tfsdk:"mfa_remember_in_hours"`
	AccountItems           types.List    `tfsdk:"account_items"`
	OrgBalance             types.Float64 `tfsdk:"org_balance"`
	UserBalance            types.Float64 `tfsdk:"user_balance"`
	BalanceCredit          types.Float64 `tfsdk:"balance_credit"`
	BalanceCurrency        types.String  `tfsdk:"balance_currency"`
	AccountMenu            types.String  `tfsdk:"account_menu"`
	DcrPolicy              types.String  `tfsdk:"dcr_policy"`
	PasswordHistoryCount   types.Int64   `tfsdk:"password_history_count"`
	DefaultTokenFields     types.List    `tfsdk:"default_token_fields"`
	EnableExclusiveSignin  types.Bool    `tfsdk:"enable_exclusive_signin"`
	MaxSessions            types.Int64   `tfsdk:"max_sessions"`
	DisableConsole         types.Bool    `tfsdk:"disable_console"`
}

// organizationSecrets are the attributes that Casdoor may mask.
var organizationSecrets = []string{"master_password", "default_password", "master_verification_code"}

func NewOrganizationResource() resource.Resource {
	return &OrganizationResource{}
}

func (r *OrganizationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_organization"
}

func (r *OrganizationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Casdoor organization.",
		MarkdownDescription: "Manages a Casdoor organization.\n\n" +
			"The resource creates the organization only, on every Casdoor version. Casdoor 4.39 and later add an " +
			"application to a new organization, `app-<name>` with password sign-in and sign-up enabled; the " +
			"resource deletes it right after creating the organization, and clears `default_application` if " +
			"Casdoor set it. Declare the applications the organization needs as `casdoor_application`: Casdoor " +
			"refuses users in an organization without one.\n\n" +
			"Casdoor leaves that application behind when an organization is deleted outside this resource, for " +
			"example in the console or one created by an earlier provider version. Creating an organization of " +
			"the same name then fails until the leftover is deleted, as it would sign users up into " +
			"the new organization.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The ID of the organization in the format 'owner/name'.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"owner": schema.StringAttribute{
				Description: "The owner of the organization. Defaults to 'admin'.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("admin"),
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Description: "The unique name of the organization.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"created_time": schema.StringAttribute{
				Description: "The time when the organization was created.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"display_name": schema.StringAttribute{
				Description: "The display name of the organization.",
				Required:    true,
			},
			"website_url": schema.StringAttribute{
				Description: "The website URL of the organization.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"logo": schema.StringAttribute{
				Description: "The logo URL of the organization.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"logo_dark": schema.StringAttribute{
				Description: "The dark mode logo URL of the organization.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"favicon": schema.StringAttribute{
				Description: "The favicon URL of the organization.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"has_privilege_consent": schema.BoolAttribute{
				Description: "Whether the organization has privilege consent enabled.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"password_type": schema.StringAttribute{
				Description: "The password hashing algorithm. Valid values: plain, bcrypt, sha256-salt, md5-salt, etc.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("bcrypt"),
			},
			"password_salt": schema.StringAttribute{
				Description: "The salt used for password hashing.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"password_options": schema.ListAttribute{
				Description: "Password complexity options.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.List{
					listplanmodifier.UseStateForUnknown(),
				},
				ElementType: types.StringType,
			},
			"password_obfuscator_type": schema.StringAttribute{
				Description: "The password obfuscator type.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"password_obfuscator_key": schema.StringAttribute{
				Description: "The password obfuscator key.",
				Optional:    true,
				Computed:    true,
				Sensitive:   true,
				Default:     stringdefault.StaticString(""),
			},
			"password_expire_days": schema.Int64Attribute{
				Description: "Number of days before password expires. 0 means no expiration.",
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(0),
			},
			"country_codes": schema.ListAttribute{
				Description: "List of allowed country codes.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.List{
					listplanmodifier.UseStateForUnknown(),
				},
				ElementType: types.StringType,
			},
			"default_avatar": schema.StringAttribute{
				Description: "The default avatar URL for users.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"default_application": schema.StringAttribute{
				Description: "The default application name for this organization. Left out, it keeps what the server has; set it to `\"\"` to clear it. To set it to a declared `casdoor_application`, name both through a shared local, as the application also refers to the organization.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"user_types": schema.ListAttribute{
				Description: "List of user types allowed in the organization.",
				Optional:    true,
				ElementType: types.StringType,
			},
			"tags": schema.ListAttribute{
				Description: "Tags for the organization.",
				Optional:    true,
				ElementType: types.StringType,
			},
			"languages": schema.ListAttribute{
				Description: "Supported languages for the organization.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.List{
					listplanmodifier.UseStateForUnknown(),
				},
				ElementType: types.StringType,
			},
			"theme_data": schema.SingleNestedAttribute{
				Description: "Theme configuration for the organization.",
				Optional:    true,
				Attributes: map[string]schema.Attribute{
					"theme_type": schema.StringAttribute{
						Description: "The theme type (e.g., 'default', 'dark').",
						Optional:    true,
					},
					"color_primary": schema.StringAttribute{
						Description: "The primary color in hex format.",
						Optional:    true,
					},
					"border_radius": schema.Int64Attribute{
						Description: "The border radius in pixels.",
						Optional:    true,
					},
					"is_compact": schema.BoolAttribute{
						Description: "Whether to use compact mode.",
						Optional:    true,
					},
					"is_enabled": schema.BoolAttribute{
						Description: "Whether the theme is enabled.",
						Optional:    true,
					},
				},
			},
			"master_password": schema.StringAttribute{
				Description: "The master password for the organization. " +
					secretDescription,
				Optional:  true,
				Computed:  true,
				Sensitive: true,
				PlanModifiers: []planmodifier.String{
					secretDefault{},
				},
			},
			"default_password": schema.StringAttribute{
				Description: "The default password for new users. " +
					secretDescription,
				Optional:  true,
				Computed:  true,
				Sensitive: true,
				PlanModifiers: []planmodifier.String{
					secretDefault{},
				},
			},
			"master_verification_code": schema.StringAttribute{
				Description: "The master verification code. " +
					secretDescription,
				Optional:  true,
				Computed:  true,
				Sensitive: true,
				PlanModifiers: []planmodifier.String{
					secretDefault{},
				},
			},
			"ip_whitelist": schema.StringAttribute{
				Description: "IP whitelist for the organization.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"init_score": schema.Int64Attribute{
				Description: "Initial score for new users.",
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(0),
			},
			"enable_soft_deletion": schema.BoolAttribute{
				Description: "Whether soft deletion is enabled.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"is_profile_public": schema.BoolAttribute{
				Description: "Whether user profiles are public by default.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"use_email_as_username": schema.BoolAttribute{
				Description: "Whether to use email as username.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"enable_tour": schema.BoolAttribute{
				Description: "Whether the tour guide is enabled.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"disable_signin": schema.BoolAttribute{
				Description: "Whether sign-in is disabled for the organization.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"ip_restriction": schema.StringAttribute{
				Description: "IP restriction rules.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"nav_items": schema.ListAttribute{
				Description: "List of navigation items.",
				Optional:    true,
				ElementType: types.StringType,
			},
			"user_nav_items": schema.ListAttribute{
				Description: "List of user navigation items.",
				Optional:    true,
				ElementType: types.StringType,
			},
			"widget_items": schema.ListAttribute{
				Description: "List of widget items.",
				Optional:    true,
				ElementType: types.StringType,
			},
			"mfa_items": schema.ListNestedAttribute{
				Description: "List of MFA configurations.",
				Optional:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							Description: "The name of the MFA method.",
							Required:    true,
						},
						"rule": schema.StringAttribute{
							Description: "The rule for the MFA method.",
							Optional:    true,
						},
					},
				},
			},
			"mfa_remember_in_hours": schema.Int64Attribute{
				Description: "Number of hours to remember MFA authentication.",
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(12),
			},
			"account_items": schema.ListNestedAttribute{
				Description: "List of account item configurations that control user profile fields visibility and editability.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.List{
					listplanmodifier.UseStateForUnknown(),
				},
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							Description: "The name of the account item (field name).",
							Required:    true,
						},
						"visible": schema.BoolAttribute{
							Description: "Whether this field is visible.",
							Optional:    true,
						},
						"view_rule": schema.StringAttribute{
							Description: "Rule for viewing this field.",
							Optional:    true,
						},
						"modify_rule": schema.StringAttribute{
							Description: "Rule for modifying this field.",
							Optional:    true,
						},
						"regex": schema.StringAttribute{
							Description: "Regex pattern for field validation.",
							Optional:    true,
						},
					},
				},
			},
			"org_balance": schema.Float64Attribute{
				Description: "The organization balance.",
				Optional:    true,
				Computed:    true,
				Default:     float64default.StaticFloat64(0),
			},
			"user_balance": schema.Float64Attribute{
				Description: "The user balance.",
				Optional:    true,
				Computed:    true,
				Default:     float64default.StaticFloat64(0),
			},
			"balance_credit": schema.Float64Attribute{
				Description: "The balance credit.",
				Optional:    true,
				Computed:    true,
				Default:     float64default.StaticFloat64(0),
			},
			"balance_currency": schema.StringAttribute{
				Description: "The balance currency.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"account_menu": schema.StringAttribute{
				Description: "The account menu configuration.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"dcr_policy": schema.StringAttribute{
				Description: "The dynamic client registration policy.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"password_history_count": schema.Int64Attribute{
				Description: "Number of recent passwords, the current one included, that a user cannot reuse when changing the password (Casdoor 4.x); capped at 24, and 0 or 1 only rejects the current password.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"default_token_fields": schema.ListAttribute{
				Description: "Token fields (the JWT-Custom claim set) given to new applications of the organization that do not set their own (Casdoor 4.x).",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				PlanModifiers: []planmodifier.List{
					listplanmodifier.UseStateForUnknown(),
				},
			},
			"enable_exclusive_signin": schema.BoolAttribute{
				Description: "Whether to limit the number of concurrent sign-in sessions of the organization's users to `max_sessions` (Casdoor 4.x).",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"max_sessions": schema.Int64Attribute{
				Description: "Maximum concurrent sessions per user when `enable_exclusive_signin` is set (Casdoor 4.x); 0 or 1 allows a single session, older sessions are signed out.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"disable_console": schema.BoolAttribute{
				Description: "Whether to block the Casdoor web console for the organization's non-admin users (Casdoor 4.x). Enforced by the web UI only; the API is not affected.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *OrganizationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// organizationPlanToSDK applies an OrganizationResourceModel onto org, leaving
// fields the provider does not manage untouched. Update passes the organization
// fetched from the server, because Casdoor overwrites every column on update,
// and the prior state.
func organizationPlanToSDK(ctx context.Context, org *casdoorsdk.Organization, plan, prior OrganizationResourceModel, createdTime string) diag.Diagnostics {
	var diags diag.Diagnostics

	passwordOptions, d := stringListToSDK(ctx, plan.PasswordOptions)
	diags.Append(d...)
	countryCodes, d := stringListToSDK(ctx, plan.CountryCodes)
	diags.Append(d...)
	userTypes, d := stringListToSDK(ctx, plan.UserTypes)
	diags.Append(d...)
	tags, d := stringListToSDK(ctx, plan.Tags)
	diags.Append(d...)
	languages, d := stringListToSDK(ctx, plan.Languages)
	diags.Append(d...)
	navItems, d := stringListToSDK(ctx, plan.NavItems)
	diags.Append(d...)
	userNavItems, d := stringListToSDK(ctx, plan.UserNavItems)
	diags.Append(d...)
	widgetItems, d := stringListToSDK(ctx, plan.WidgetItems)
	diags.Append(d...)
	defaultTokenFields, d := stringListToSDK(ctx, plan.DefaultTokenFields)
	diags.Append(d...)
	if diags.HasError() {
		return diags
	}

	// Convert nested objects.
	var themeData *casdoorsdk.ThemeData
	if !plan.ThemeData.IsNull() {
		var themeModel ThemeDataModel
		diags.Append(plan.ThemeData.As(ctx, &themeModel, basetypes.ObjectAsOptions{})...)
		if diags.HasError() {
			return diags
		}
		themeData = &casdoorsdk.ThemeData{
			ThemeType:    themeModel.ThemeType.ValueString(),
			ColorPrimary: themeModel.ColorPrimary.ValueString(),
			BorderRadius: int(themeModel.BorderRadius.ValueInt64()),
			IsCompact:    themeModel.IsCompact.ValueBool(),
			IsEnabled:    themeModel.IsEnabled.ValueBool(),
		}
	}

	mfaItems := make([]*casdoorsdk.MfaItem, 0)
	if !plan.MfaItems.IsNull() {
		var mfaModels []MfaItemModel
		diags.Append(plan.MfaItems.ElementsAs(ctx, &mfaModels, false)...)
		if diags.HasError() {
			return diags
		}
		for _, m := range mfaModels {
			mfaItems = append(mfaItems, &casdoorsdk.MfaItem{
				Name: m.Name.ValueString(),
				Rule: m.Rule.ValueString(),
			})
		}
	}

	accountItems := make([]*casdoorsdk.AccountItem, 0)
	if !plan.AccountItems.IsNull() && !plan.AccountItems.IsUnknown() {
		var accountModels []AccountItemModel
		diags.Append(plan.AccountItems.ElementsAs(ctx, &accountModels, false)...)
		if diags.HasError() {
			return diags
		}
		names := make([]string, 0, len(accountModels))
		for _, a := range accountModels {
			names = append(names, a.Name.ValueString())
		}
		items := newListItems(org.AccountItems, func(i *casdoorsdk.AccountItem) string { return i.Name }, names, false)
		for _, a := range accountModels {
			accountItems = append(accountItems, items.build(a.Name.ValueString(), func(item *casdoorsdk.AccountItem) {
				item.Name = a.Name.ValueString()
				item.Visible = a.Visible.ValueBool()
				item.ViewRule = a.ViewRule.ValueString()
				item.ModifyRule = a.ModifyRule.ValueString()
				item.Regex = a.Regex.ValueString()
			}))
		}
	}

	org.Owner = plan.Owner.ValueString()
	org.Name = plan.Name.ValueString()
	org.CreatedTime = createdTime
	org.DisplayName = plan.DisplayName.ValueString()
	org.WebsiteUrl = plan.WebsiteURL.ValueString()
	org.Logo = plan.Logo.ValueString()
	org.LogoDark = plan.LogoDark.ValueString()
	org.Favicon = plan.Favicon.ValueString()
	org.HasPrivilegeConsent = plan.HasPrivilegeConsent.ValueBool()
	org.PasswordType = plan.PasswordType.ValueString()
	org.PasswordSalt = plan.PasswordSalt.ValueString()
	org.PasswordOptions = passwordOptions
	org.PasswordObfuscatorType = plan.PasswordObfuscatorType.ValueString()
	org.PasswordObfuscatorKey = plan.PasswordObfuscatorKey.ValueString()
	org.PasswordExpireDays = int(plan.PasswordExpireDays.ValueInt64())
	org.CountryCodes = countryCodes
	org.DefaultAvatar = plan.DefaultAvatar.ValueString()
	org.UserTypes = userTypes
	org.Tags = tags
	org.Languages = languages
	org.ThemeData = themeData
	org.MasterPassword = secretToSDK(org.MasterPassword, plan.MasterPassword, prior.MasterPassword)
	org.DefaultPassword = secretToSDK(org.DefaultPassword, plan.DefaultPassword, prior.DefaultPassword)
	org.MasterVerificationCode = secretToSDK(org.MasterVerificationCode, plan.MasterVerificationCode, prior.MasterVerificationCode)
	org.IpWhitelist = plan.IPWhitelist.ValueString()
	org.InitScore = int(plan.InitScore.ValueInt64())
	org.EnableSoftDeletion = plan.EnableSoftDeletion.ValueBool()
	org.IsProfilePublic = plan.IsProfilePublic.ValueBool()
	org.UseEmailAsUsername = plan.UseEmailAsUsername.ValueBool()
	org.EnableTour = plan.EnableTour.ValueBool()
	org.DisableSignin = plan.DisableSignin.ValueBool()
	org.IpRestriction = plan.IPRestriction.ValueString()
	org.NavItems = navItems
	org.UserNavItems = userNavItems
	org.WidgetItems = widgetItems
	org.MfaItems = mfaItems
	org.MfaRememberInHours = int(plan.MfaRememberInHours.ValueInt64())
	org.AccountItems = accountItems
	org.OrgBalance = plan.OrgBalance.ValueFloat64()
	org.UserBalance = plan.UserBalance.ValueFloat64()
	org.BalanceCredit = plan.BalanceCredit.ValueFloat64()
	org.BalanceCurrency = plan.BalanceCurrency.ValueString()
	org.AccountMenu = plan.AccountMenu.ValueString()
	org.DcrPolicy = plan.DcrPolicy.ValueString()
	if isConfigured(plan.DefaultApplication) {
		org.DefaultApplication = plan.DefaultApplication.ValueString()
	}
	if isConfigured(plan.PasswordHistoryCount) {
		org.PasswordHistoryCount = int(plan.PasswordHistoryCount.ValueInt64())
	}
	if isConfigured(plan.DefaultTokenFields) {
		org.DefaultTokenFields = defaultTokenFields
	}
	if isConfigured(plan.EnableExclusiveSignin) {
		org.EnableExclusiveSignin = plan.EnableExclusiveSignin.ValueBool()
	}
	if isConfigured(plan.MaxSessions) {
		org.MaxSessions = int(plan.MaxSessions.ValueInt64())
	}
	if isConfigured(plan.DisableConsole) {
		org.DisableConsole = plan.DisableConsole.ValueBool()
	}

	return diags
}

// resolveUnconfiguredOrganization sets the plan's unknown optional attributes,
// the ones left out of the configuration, to what the server has.
func resolveUnconfiguredOrganization(ctx context.Context, plan *OrganizationResourceModel, org *casdoorsdk.Organization) diag.Diagnostics {
	if plan.DefaultApplication.IsUnknown() {
		plan.DefaultApplication = types.StringValue(org.DefaultApplication)
	}
	if plan.PasswordHistoryCount.IsUnknown() {
		plan.PasswordHistoryCount = types.Int64Value(int64(org.PasswordHistoryCount))
	}
	if plan.EnableExclusiveSignin.IsUnknown() {
		plan.EnableExclusiveSignin = types.BoolValue(org.EnableExclusiveSignin)
	}
	if plan.MaxSessions.IsUnknown() {
		plan.MaxSessions = types.Int64Value(int64(org.MaxSessions))
	}
	if plan.DisableConsole.IsUnknown() {
		plan.DisableConsole = types.BoolValue(org.DisableConsole)
	}

	var diags diag.Diagnostics
	plan.DefaultTokenFields, diags = resolveStringList(ctx, plan.DefaultTokenFields, org.DefaultTokenFields)

	return diags
}

func (r *OrganizationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan OrganizationResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	createdTime := plan.CreatedTime.ValueString()
	if createdTime == "" {
		createdTime = time.Now().UTC().Format(time.RFC3339)
	}

	org := &casdoorsdk.Organization{}
	diags := organizationPlanToSDK(ctx, org, plan, OrganizationResourceModel{}, createdTime)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	serverCreatesApplication, leftovers, err := r.inspectApplicationsBeforeCreate(plan.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Listing Applications",
			fmt.Sprintf("Could not list applications before creating organization %q: %s", plan.Name.ValueString(), err),
		)
		return
	}
	if len(leftovers) > 0 {
		resp.Diagnostics.AddError(
			"Leftover Casdoor Application",
			fmt.Sprintf("Casdoor left application %s behind from an earlier organization named %q: it would sign users up "+
				"into the new organization. Delete it in Casdoor before creating the organization.", strings.Join(leftovers, ", "), plan.Name.ValueString()),
		)
		return
	}

	ok, err := r.client.AddOrganization(org)
	if sdkError(&resp.Diagnostics, ok, err, fmt.Sprintf("creating organization %q", plan.Name.ValueString())) {
		return
	}

	// Casdoor 4.39 and later add an application to a new organization. The
	// resource creates the organization only: applications are declared.
	if serverCreatesApplication {
		resp.Diagnostics.Append(r.undoServerCreatedApplications(ctx, plan.Owner.ValueString(), plan.Name.ValueString(), isConfigured(plan.DefaultApplication))...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	// Read back the organization to get server-generated values like CreatedTime.
	createdOrg, err := r.client.GetOrganization(plan.Owner.ValueString() + "/" + plan.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Organization",
			fmt.Sprintf("Could not read organization %q after creation: %s", plan.Name.ValueString(), err),
		)
		return
	}

	// Populate from the server response, not the request: Casdoor fills in
	// defaults (account items, languages, country codes, ...) on create.
	if createdOrg != nil {
		plan.CreatedTime = types.StringValue(createdOrg.CreatedTime)
		plan.BalanceCurrency = types.StringValue(createdOrg.BalanceCurrency)

		plan.PasswordOptions, diags = stringListState(ctx, plan.PasswordOptions, createdOrg.PasswordOptions)
		resp.Diagnostics.Append(diags...)
		plan.CountryCodes, diags = stringListState(ctx, plan.CountryCodes, createdOrg.CountryCodes)
		resp.Diagnostics.Append(diags...)
		plan.UserTypes, diags = stringListState(ctx, plan.UserTypes, createdOrg.UserTypes)
		resp.Diagnostics.Append(diags...)
		plan.Tags, diags = stringListState(ctx, plan.Tags, createdOrg.Tags)
		resp.Diagnostics.Append(diags...)
		plan.Languages, diags = stringListState(ctx, plan.Languages, createdOrg.Languages)
		resp.Diagnostics.Append(diags...)
		plan.NavItems, diags = stringListState(ctx, plan.NavItems, createdOrg.NavItems)
		resp.Diagnostics.Append(diags...)
		plan.UserNavItems, diags = stringListState(ctx, plan.UserNavItems, createdOrg.UserNavItems)
		resp.Diagnostics.Append(diags...)
		plan.WidgetItems, diags = stringListState(ctx, plan.WidgetItems, createdOrg.WidgetItems)
		resp.Diagnostics.Append(diags...)
		resp.Diagnostics.Append(resolveUnconfiguredOrganization(ctx, &plan, createdOrg)...)
		if len(createdOrg.MfaItems) == 0 {
			plan.MfaItems = keepEmptyList(plan.MfaItems, types.ListNull(types.ObjectType{AttrTypes: MfaItemAttrTypes()}))
		}
		plan.AccountItems, diags = accountItemsFromSDK(createdOrg.AccountItems)
		resp.Diagnostics.Append(diags...)
	}

	plan.ID = types.StringValue(plan.Owner.ValueString() + "/" + plan.Name.ValueString())

	resp.Diagnostics.Append(recordSecrets(ctx, resp.Private, req.Config, organizationSecrets...)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

// serverApplicationRedirectURI is the redirect URI of the application Casdoor
// 4.39 and later create with an organization.
const serverApplicationRedirectURI = "http://localhost:9000/callback"

// failServerApplicationDeletes holds organization names for which tests make
// deleting the application Casdoor created fail.
var failServerApplicationDeletes sync.Map

// deleteServerApplication deletes an application Casdoor created.
func deleteServerApplication(client *casdoorsdk.Client, app *casdoorsdk.Application) error {
	if _, fail := failServerApplicationDeletes.Load(app.Organization); fail {
		return fmt.Errorf("injected failure")
	}
	ok, err := client.DeleteApplication(&casdoorsdk.Application{Owner: app.Owner, Name: app.Name, Organization: app.Organization})
	if err == nil && !ok {
		err = fmt.Errorf("the server deleted nothing")
	}
	return err
}

// isServerCreatedApplication tells whether app is the one Casdoor 4.39 and
// later create with organization: app-<name>, or app-<name>-<6 random
// characters> when that name is taken, in the Default category with a
// localhost redirect URI. Applications this provider creates have neither
// unless the configuration sets both.
func isServerCreatedApplication(app *casdoorsdk.Application, organization string) bool {
	name := regexp.MustCompile("^app-" + regexp.QuoteMeta(organization) + "(-[0-9a-z]{6})?$")
	return app.Organization == organization &&
		name.MatchString(app.Name) &&
		app.Category == "Default" &&
		len(app.RedirectUris) == 1 && app.RedirectUris[0] == serverApplicationRedirectURI
}

// inspectApplicationsBeforeCreate tells whether Casdoor 4.39 and later will
// create an application when they add organization, which they do only when
// no application names it and none is shared. It also returns the
// applications that look like one Casdoor created with an earlier organization
// of that name and left behind when it was deleted.
func (r *OrganizationResource) inspectApplicationsBeforeCreate(organization string) (bool, []string, error) {
	apps, err := r.client.GetApplications()
	if err != nil {
		return false, nil, err
	}
	creates := true
	var leftovers []string
	for _, app := range apps {
		if app == nil {
			continue
		}
		if app.Organization == organization || app.IsShared {
			creates = false
		}
		if isServerCreatedApplication(app, organization) {
			leftovers = append(leftovers, app.Owner+"/"+app.Name)
		}
	}

	return creates, leftovers, nil
}

// undoServerCreatedApplications deletes the application Casdoor created along
// with the organization, so that the resource creates the organization only,
// as on servers before 4.39. If default_application was left out, Casdoor made
// that application the default, so it is cleared again.
//
// If an application cannot be deleted, it deletes the organization again and
// returns an error, so that Create leaves nothing Terraform does not know.
func (r *OrganizationResource) undoServerCreatedApplications(ctx context.Context, owner, organization string, defaultConfigured bool) diag.Diagnostics {
	var diags diag.Diagnostics
	apps, err := r.client.GetApplications()
	if err != nil {
		diags.AddError(
			"Error Listing Applications",
			fmt.Sprintf("Could not list the applications Casdoor created with organization %q: %s", organization, err),
		)
		return r.rollBackOrganization(diags, owner, organization)
	}

	deleted := map[string]bool{}
	for _, app := range apps {
		if app == nil || !isServerCreatedApplication(app, organization) {
			continue
		}
		if err := deleteServerApplication(r.client, app); err != nil {
			diags.AddError(
				"Error Deleting Application",
				fmt.Sprintf("Casdoor created application %s/%s with organization %q, and deleting it failed: %s. "+
					"Delete that application in Casdoor before applying again.", app.Owner, app.Name, organization, err),
			)
			continue
		}
		tflog.Debug(ctx, "Deleted the application Casdoor created with the organization", map[string]any{"organization": organization, "application": app.Name})
		deleted[app.Name] = true
	}
	if diags.HasError() {
		return r.rollBackOrganization(diags, owner, organization)
	}
	if len(deleted) == 0 || defaultConfigured {
		return diags
	}

	org, err := r.client.GetOrganization(owner + "/" + organization)
	if err != nil || org == nil {
		diags.AddError("Error Reading Organization", fmt.Sprintf("Could not read organization %q to clear its default application: %v", organization, err))
		return r.rollBackOrganization(diags, owner, organization)
	}
	if !deleted[org.DefaultApplication] {
		return diags
	}
	org.DefaultApplication = ""
	ok, err := r.client.UpdateOrganization(org)
	if sdkError(&diags, ok, err, fmt.Sprintf("clearing the default application of organization %q", organization)) {
		return r.rollBackOrganization(diags, owner, organization)
	}

	return diags
}

// rollBackOrganization deletes the organization Create made when completing it
// failed, and adds what it did to diags.
func (r *OrganizationResource) rollBackOrganization(diags diag.Diagnostics, owner, organization string) diag.Diagnostics {
	ok, err := r.client.DeleteOrganization(&casdoorsdk.Organization{Owner: owner, Name: organization})
	if err == nil && !ok {
		err = fmt.Errorf("the server deleted nothing")
	}
	if err != nil {
		diags.AddError(
			"Error Rolling Back Organization",
			fmt.Sprintf("Creating organization %s/%s did not complete, and deleting it again failed: %s. "+
				"Delete it in Casdoor, or import it, before applying again.", owner, organization, err),
		)
	}

	return diags
}

func (r *OrganizationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state OrganizationResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	org, err := r.client.GetOrganization(state.Owner.ValueString() + "/" + state.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Organization",
			fmt.Sprintf("Could not read organization %q: %s", state.Name.ValueString(), err),
		)
		return
	}

	if org == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	// Set scalar fields.
	state.ID = types.StringValue(org.Owner + "/" + org.Name)
	state.Owner = types.StringValue(org.Owner)
	state.Name = types.StringValue(org.Name)
	state.CreatedTime = types.StringValue(org.CreatedTime)
	state.DisplayName = types.StringValue(org.DisplayName)
	state.WebsiteURL = types.StringValue(org.WebsiteUrl)
	state.Logo = types.StringValue(org.Logo)
	state.LogoDark = types.StringValue(org.LogoDark)
	state.Favicon = types.StringValue(org.Favicon)
	state.HasPrivilegeConsent = types.BoolValue(org.HasPrivilegeConsent)
	state.PasswordType = types.StringValue(org.PasswordType)
	state.PasswordSalt = types.StringValue(org.PasswordSalt)
	state.PasswordObfuscatorType = types.StringValue(org.PasswordObfuscatorType)
	state.PasswordObfuscatorKey = types.StringValue(org.PasswordObfuscatorKey)
	state.PasswordExpireDays = types.Int64Value(int64(org.PasswordExpireDays))
	state.DefaultAvatar = types.StringValue(org.DefaultAvatar)
	state.DefaultApplication = types.StringValue(org.DefaultApplication)
	secrets, secretDiags := newSecretReader(ctx, req.Private)
	resp.Diagnostics.Append(secretDiags...)
	state.MasterPassword = secrets.read("master_password", state.MasterPassword, org.MasterPassword)
	state.DefaultPassword = secrets.read("default_password", state.DefaultPassword, org.DefaultPassword)
	state.MasterVerificationCode = secrets.read("master_verification_code", state.MasterVerificationCode, org.MasterVerificationCode)
	resp.Diagnostics.Append(secrets.save(ctx, resp.Private)...)

	state.IPWhitelist = types.StringValue(org.IpWhitelist)
	state.InitScore = types.Int64Value(int64(org.InitScore))
	state.EnableSoftDeletion = types.BoolValue(org.EnableSoftDeletion)
	state.IsProfilePublic = types.BoolValue(org.IsProfilePublic)
	state.UseEmailAsUsername = types.BoolValue(org.UseEmailAsUsername)
	state.EnableTour = types.BoolValue(org.EnableTour)
	state.DisableSignin = types.BoolValue(org.DisableSignin)
	state.IPRestriction = types.StringValue(org.IpRestriction)
	state.MfaRememberInHours = types.Int64Value(int64(org.MfaRememberInHours))
	state.OrgBalance = types.Float64Value(org.OrgBalance)
	state.UserBalance = types.Float64Value(org.UserBalance)
	state.BalanceCredit = types.Float64Value(org.BalanceCredit)
	state.BalanceCurrency = types.StringValue(org.BalanceCurrency)
	state.AccountMenu = types.StringValue(org.AccountMenu)
	state.DcrPolicy = types.StringValue(org.DcrPolicy)
	state.PasswordHistoryCount = types.Int64Value(int64(org.PasswordHistoryCount))
	state.EnableExclusiveSignin = types.BoolValue(org.EnableExclusiveSignin)
	state.MaxSessions = types.Int64Value(int64(org.MaxSessions))
	state.DisableConsole = types.BoolValue(org.DisableConsole)

	// Convert string slices to list types.
	var diags diag.Diagnostics

	state.PasswordOptions, diags = stringListState(ctx, state.PasswordOptions, org.PasswordOptions)
	resp.Diagnostics.Append(diags...)
	state.CountryCodes, diags = stringListState(ctx, state.CountryCodes, org.CountryCodes)
	resp.Diagnostics.Append(diags...)
	state.UserTypes, diags = stringListState(ctx, state.UserTypes, org.UserTypes)
	resp.Diagnostics.Append(diags...)
	state.Tags, diags = stringListState(ctx, state.Tags, org.Tags)
	resp.Diagnostics.Append(diags...)
	state.Languages, diags = stringListState(ctx, state.Languages, org.Languages)
	resp.Diagnostics.Append(diags...)
	state.NavItems, diags = stringListState(ctx, state.NavItems, org.NavItems)
	resp.Diagnostics.Append(diags...)
	state.UserNavItems, diags = stringListState(ctx, state.UserNavItems, org.UserNavItems)
	resp.Diagnostics.Append(diags...)
	state.WidgetItems, diags = stringListState(ctx, state.WidgetItems, org.WidgetItems)
	resp.Diagnostics.Append(diags...)
	state.DefaultTokenFields, diags = readStringList(ctx, state.DefaultTokenFields, org.DefaultTokenFields)
	resp.Diagnostics.Append(diags...)

	// Convert ThemeData to object type.
	if org.ThemeData != nil {
		themeObj, diags := types.ObjectValue(ThemeDataAttrTypes(), map[string]attr.Value{
			"theme_type":    types.StringValue(org.ThemeData.ThemeType),
			"color_primary": types.StringValue(org.ThemeData.ColorPrimary),
			"border_radius": types.Int64Value(int64(org.ThemeData.BorderRadius)),
			"is_compact":    types.BoolValue(org.ThemeData.IsCompact),
			"is_enabled":    types.BoolValue(org.ThemeData.IsEnabled),
		})
		resp.Diagnostics.Append(diags...)
		state.ThemeData = themeObj
	} else {
		state.ThemeData = types.ObjectNull(ThemeDataAttrTypes())
	}

	// Convert MfaItems to list of objects.
	if len(org.MfaItems) > 0 {
		mfaObjList := make([]attr.Value, 0, len(org.MfaItems))
		for _, m := range org.MfaItems {
			mfaObj, diags := types.ObjectValue(MfaItemAttrTypes(), map[string]attr.Value{
				"name": types.StringValue(m.Name),
				"rule": types.StringValue(m.Rule),
			})
			resp.Diagnostics.Append(diags...)
			mfaObjList = append(mfaObjList, mfaObj)
		}
		mfaList, diags := types.ListValue(types.ObjectType{AttrTypes: MfaItemAttrTypes()}, mfaObjList)
		resp.Diagnostics.Append(diags...)
		state.MfaItems = mfaList
	} else {
		state.MfaItems = keepEmptyList(state.MfaItems, types.ListNull(types.ObjectType{AttrTypes: MfaItemAttrTypes()}))
	}

	// Convert AccountItems to list of objects.
	state.AccountItems, diags = accountItemsFromSDK(org.AccountItems)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *OrganizationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state OrganizationResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := plan.Owner.ValueString() + "/" + plan.Name.ValueString()
	org, err := r.client.GetOrganization(id)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Organization",
			fmt.Sprintf("Could not read organization %q before update: %s", id, err),
		)
		return
	}
	if org == nil {
		resp.Diagnostics.AddError(
			"Error Reading Organization",
			fmt.Sprintf("Organization %q not found before update", id),
		)
		return
	}

	diags := organizationPlanToSDK(ctx, org, plan, state, plan.CreatedTime.ValueString())
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	ok, err := r.client.UpdateOrganization(org)
	if sdkError(&resp.Diagnostics, ok, err, fmt.Sprintf("updating organization %q", plan.Name.ValueString())) {
		return
	}

	// Set list values to null if empty to match plan.
	plan.PasswordOptions, diags = stringListState(ctx, plan.PasswordOptions, org.PasswordOptions)
	resp.Diagnostics.Append(diags...)
	plan.CountryCodes, diags = stringListState(ctx, plan.CountryCodes, org.CountryCodes)
	resp.Diagnostics.Append(diags...)
	plan.UserTypes, diags = stringListState(ctx, plan.UserTypes, org.UserTypes)
	resp.Diagnostics.Append(diags...)
	plan.Tags, diags = stringListState(ctx, plan.Tags, org.Tags)
	resp.Diagnostics.Append(diags...)
	plan.Languages, diags = stringListState(ctx, plan.Languages, org.Languages)
	resp.Diagnostics.Append(diags...)
	plan.NavItems, diags = stringListState(ctx, plan.NavItems, org.NavItems)
	resp.Diagnostics.Append(diags...)
	plan.UserNavItems, diags = stringListState(ctx, plan.UserNavItems, org.UserNavItems)
	resp.Diagnostics.Append(diags...)
	plan.WidgetItems, diags = stringListState(ctx, plan.WidgetItems, org.WidgetItems)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resolveUnconfiguredOrganization(ctx, &plan, org)...)
	if len(org.MfaItems) == 0 {
		plan.MfaItems = keepEmptyList(plan.MfaItems, types.ListNull(types.ObjectType{AttrTypes: MfaItemAttrTypes()}))
	}
	plan.AccountItems, diags = accountItemsFromSDK(org.AccountItems)
	resp.Diagnostics.Append(diags...)

	plan.ID = types.StringValue(plan.Owner.ValueString() + "/" + plan.Name.ValueString())

	resp.Diagnostics.Append(recordSecrets(ctx, resp.Private, req.Config, organizationSecrets...)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

// ModifyPlan warns about nested entries that an update cannot tell apart.
func (r *OrganizationResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	warnDuplicateNames(ctx, req, resp, "account_items", "tab")
}

func (r *OrganizationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state OrganizationResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	org := &casdoorsdk.Organization{
		Owner: state.Owner.ValueString(),
		Name:  state.Name.ValueString(),
	}

	ok, err := r.client.DeleteOrganization(org)
	if sdkError(&resp.Diagnostics, ok, err, fmt.Sprintf("deleting organization %q", state.Name.ValueString())) {
		return
	}
}

func (r *OrganizationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importStateOwnerName(ctx, req, resp)
}
