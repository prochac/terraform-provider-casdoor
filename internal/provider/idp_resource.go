// Copyright (c) HashiCorp, Inc.

package provider

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/casdoor/casdoor-go-sdk/casdoorsdk"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &IdpResource{}
	_ resource.ResourceWithConfigure   = &IdpResource{}
	_ resource.ResourceWithImportState = &IdpResource{}
	_ resource.ResourceWithModifyPlan  = &IdpResource{}
)

type IdpResource struct {
	client *casdoorsdk.Client
}

type IdpResourceModel struct {
	ID                     types.String `tfsdk:"id"`
	Owner                  types.String `tfsdk:"owner"`
	Name                   types.String `tfsdk:"name"`
	DisplayName            types.String `tfsdk:"display_name"`
	Category               types.String `tfsdk:"category"`
	Type                   types.String `tfsdk:"type"`
	SubType                types.String `tfsdk:"sub_type"`
	Method                 types.String `tfsdk:"method"`
	ClientID               types.String `tfsdk:"client_id"`
	ClientSecret           types.String `tfsdk:"client_secret"`
	ClientID2              types.String `tfsdk:"client_id_2"`
	ClientSecret2          types.String `tfsdk:"client_secret_2"`
	Cert                   types.String `tfsdk:"cert"`
	CustomAuthURL          types.String `tfsdk:"custom_auth_url"`
	CustomTokenURL         types.String `tfsdk:"custom_token_url"`
	CustomUserInfoURL      types.String `tfsdk:"custom_user_info_url"`
	CustomLogo             types.String `tfsdk:"custom_logo"`
	Scopes                 types.String `tfsdk:"scopes"`
	UserMapping            types.Map    `tfsdk:"user_mapping"`
	Host                   types.String `tfsdk:"host"`
	Port                   types.Int64  `tfsdk:"port"`
	DisableSSL             types.Bool   `tfsdk:"disable_ssl"`
	Title                  types.String `tfsdk:"title"`
	Content                types.String `tfsdk:"content"`
	Receiver               types.String `tfsdk:"receiver"`
	RegionID               types.String `tfsdk:"region_id"`
	SignName               types.String `tfsdk:"sign_name"`
	TemplateCode           types.String `tfsdk:"template_code"`
	AppID                  types.String `tfsdk:"app_id"`
	Endpoint               types.String `tfsdk:"endpoint"`
	IntranetEndpoint       types.String `tfsdk:"intranet_endpoint"`
	Domain                 types.String `tfsdk:"domain"`
	Bucket                 types.String `tfsdk:"bucket"`
	PathPrefix             types.String `tfsdk:"path_prefix"`
	Metadata               types.String `tfsdk:"metadata"`
	IdP                    types.String `tfsdk:"idp"`
	IssuerURL              types.String `tfsdk:"issuer_url"`
	EnableSignAuthnRequest types.Bool   `tfsdk:"enable_sign_authn_request"`
	ProviderURL            types.String `tfsdk:"provider_url"`
	CreatedTime            types.String `tfsdk:"created_time"`
	HttpHeaders            types.Map    `tfsdk:"http_headers"`
	EmailRegex             types.String `tfsdk:"email_regex"`
	EnableProxy            types.Bool   `tfsdk:"enable_proxy"`
	EnablePkce             types.Bool   `tfsdk:"enable_pkce"`
	SslMode                types.String `tfsdk:"ssl_mode"`

	RequireMessageAuthenticator types.Bool `tfsdk:"require_message_authenticator"`
}

// idpSecrets are the attributes that Casdoor may mask.
var idpSecrets = []string{"client_secret", "client_secret_2", "content", "metadata"}

func NewIdpResource() resource.Resource {
	return &IdpResource{}
}

func (r *IdpResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_provider"
}

func (r *IdpResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Casdoor identity provider (OAuth, SAML, etc.).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The ID of the identity provider in the format 'owner/name'.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"owner": schema.StringAttribute{
				Description: "The organization that owns this provider.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Description: "The unique name of the provider.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"created_time": schema.StringAttribute{
				Description: "The time when the provider was created.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"display_name": schema.StringAttribute{
				Description: "The display name of the provider.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"category": schema.StringAttribute{
				Description: "The category of the provider (e.g., 'OAuth', 'SAML', 'Email', 'SMS', 'Storage').",
				Required:    true,
			},
			"type": schema.StringAttribute{
				Description: "The type of the provider (e.g., 'Google', 'GitHub', 'SAML', 'AWS S3').",
				Required:    true,
			},
			"sub_type": schema.StringAttribute{
				Description: "The sub-type of the provider.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"method": schema.StringAttribute{
				Description: "The authentication method.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"client_id": schema.StringAttribute{
				Description: "The OAuth client ID.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"client_secret": schema.StringAttribute{
				Description: "The OAuth client secret. " +
					secretDescription,
				Optional:  true,
				Computed:  true,
				Sensitive: true,
				PlanModifiers: []planmodifier.String{
					secretDefault{},
				},
			},
			"client_id_2": schema.StringAttribute{
				Description: "Secondary client ID (for some providers).",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"client_secret_2": schema.StringAttribute{
				Description: "Secondary client secret (for some providers). " +
					secretDescription,
				Optional:  true,
				Computed:  true,
				Sensitive: true,
				PlanModifiers: []planmodifier.String{
					secretDefault{},
				},
			},
			"cert": schema.StringAttribute{
				Description: "The certificate name for this provider.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"custom_auth_url": schema.StringAttribute{
				Description: "Custom authorization URL for OAuth.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"custom_token_url": schema.StringAttribute{
				Description: "Custom token URL for OAuth.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"custom_user_info_url": schema.StringAttribute{
				Description: "Custom user info URL for OAuth.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"custom_logo": schema.StringAttribute{
				Description: "Custom logo URL for the provider.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"scopes": schema.StringAttribute{
				Description: "OAuth scopes (comma-separated).",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"user_mapping": schema.MapAttribute{
				Description: "Mapping of provider user attributes to Casdoor user fields.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Default:     mapdefault.StaticValue(types.MapValueMust(types.StringType, map[string]attr.Value{})),
			},
			"host": schema.StringAttribute{
				Description: "Host for email/SMS providers.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"port": schema.Int64Attribute{
				Description: "Port for email/SMS providers.",
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(0),
			},
			"disable_ssl": schema.BoolAttribute{
				Description: "Whether to disable SSL.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"title": schema.StringAttribute{
				Description: "Title for email templates.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"content": schema.StringAttribute{
				Description: "Content for email/SMS templates.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					secretDefault{},
				},
			},
			"receiver": schema.StringAttribute{
				Description: "Receiver for notifications.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"region_id": schema.StringAttribute{
				Description: "Region ID for cloud providers.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"sign_name": schema.StringAttribute{
				Description: "Sign name for SMS providers.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"template_code": schema.StringAttribute{
				Description: "Template code for SMS providers.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"app_id": schema.StringAttribute{
				Description: "App ID for certain providers.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"endpoint": schema.StringAttribute{
				Description: "Endpoint for storage/cloud providers.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"intranet_endpoint": schema.StringAttribute{
				Description: "Intranet endpoint for storage providers.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"domain": schema.StringAttribute{
				Description: "Domain for the provider.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"bucket": schema.StringAttribute{
				Description: "Bucket name for storage providers.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"path_prefix": schema.StringAttribute{
				Description: "Path prefix for storage providers.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"metadata": schema.StringAttribute{
				Description: "Provider metadata (e.g., SAML metadata XML).",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					secretDefault{},
				},
			},
			"idp": schema.StringAttribute{
				Description: "Identity provider identifier.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"issuer_url": schema.StringAttribute{
				Description: "SAML/OIDC issuer URL.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"enable_sign_authn_request": schema.BoolAttribute{
				Description: "Whether to sign SAML authentication requests.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"provider_url": schema.StringAttribute{
				Description: "The provider URL.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"http_headers": schema.MapAttribute{
				Description: "HTTP headers to include in requests to the provider. Casdoor 4.x does not return the values, " +
					"so a value changed outside Terraform does not show in the plan.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Default:     mapdefault.StaticValue(types.MapValueMust(types.StringType, map[string]attr.Value{})),
			},
			"email_regex": schema.StringAttribute{
				Description: "Regex pattern for validating email addresses from this provider.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"enable_proxy": schema.BoolAttribute{
				Description: "Whether to enable proxy for this provider.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"enable_pkce": schema.BoolAttribute{
				Description: "Whether to enable PKCE for this provider.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"ssl_mode": schema.StringAttribute{
				Description: "The SSL mode for database connections (e.g., 'disable', 'require', 'verify-full').",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"require_message_authenticator": schema.BoolAttribute{
				Description: "Whether to verify the Message-Authenticator attribute of RADIUS responses, for RADIUS MFA providers (Casdoor 4.x).",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *IdpResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// idpPlanToSDK applies an IdpResourceModel onto provider, leaving fields the
// provider does not manage untouched. Update passes the provider fetched from
// the server, because Casdoor overwrites every column on update, and the prior
// state.
func idpPlanToSDK(ctx context.Context, provider *casdoorsdk.Provider, plan, prior IdpResourceModel, createdTime string) diag.Diagnostics {
	// Casdoor takes a masked content or metadata as unchanged only for the type
	// that has such a secret, and would store the mask for another.
	typeChanged := !plan.Type.Equal(prior.Type)

	var diags diag.Diagnostics

	var userMapping map[string]string
	if !plan.UserMapping.IsNull() {
		userMapping = make(map[string]string)
		diags.Append(plan.UserMapping.ElementsAs(ctx, &userMapping, false)...)
		if diags.HasError() {
			return diags
		}
	}

	var httpHeaders map[string]string
	if !plan.HttpHeaders.IsNull() {
		httpHeaders = make(map[string]string)
		diags.Append(plan.HttpHeaders.ElementsAs(ctx, &httpHeaders, false)...)
		if diags.HasError() {
			return diags
		}
	}

	provider.Owner = plan.Owner.ValueString()
	provider.Name = plan.Name.ValueString()
	provider.CreatedTime = createdTime
	provider.DisplayName = plan.DisplayName.ValueString()
	provider.Category = plan.Category.ValueString()
	provider.Type = plan.Type.ValueString()
	provider.SubType = plan.SubType.ValueString()
	provider.Method = plan.Method.ValueString()
	provider.ClientId = plan.ClientID.ValueString()
	provider.ClientSecret = secretToSDK(provider.ClientSecret, plan.ClientSecret, prior.ClientSecret)
	provider.ClientId2 = plan.ClientID2.ValueString()
	provider.ClientSecret2 = secretToSDK(provider.ClientSecret2, plan.ClientSecret2, prior.ClientSecret2)
	provider.Cert = plan.Cert.ValueString()
	provider.CustomAuthUrl = plan.CustomAuthURL.ValueString()
	provider.CustomTokenUrl = plan.CustomTokenURL.ValueString()
	provider.CustomUserInfoUrl = plan.CustomUserInfoURL.ValueString()
	provider.CustomLogo = plan.CustomLogo.ValueString()
	provider.Scopes = plan.Scopes.ValueString()
	provider.UserMapping = userMapping
	provider.Host = plan.Host.ValueString()
	provider.Port = int(plan.Port.ValueInt64())
	provider.DisableSsl = plan.DisableSSL.ValueBool()
	provider.Title = plan.Title.ValueString()
	provider.Content = secretToSDK(provider.Content, plan.Content, prior.Content)
	if typeChanged && provider.Content == maskedSecret {
		provider.Content = ""
	}
	provider.Receiver = plan.Receiver.ValueString()
	provider.RegionId = plan.RegionID.ValueString()
	provider.SignName = plan.SignName.ValueString()
	provider.TemplateCode = plan.TemplateCode.ValueString()
	provider.AppId = plan.AppID.ValueString()
	provider.Endpoint = plan.Endpoint.ValueString()
	provider.IntranetEndpoint = plan.IntranetEndpoint.ValueString()
	provider.Domain = plan.Domain.ValueString()
	provider.Bucket = plan.Bucket.ValueString()
	provider.PathPrefix = plan.PathPrefix.ValueString()
	provider.Metadata = secretToSDK(provider.Metadata, plan.Metadata, prior.Metadata)
	if typeChanged && provider.Metadata == maskedSecret {
		provider.Metadata = ""
	}
	provider.IdP = plan.IdP.ValueString()
	provider.IssuerUrl = plan.IssuerURL.ValueString()
	provider.EnableSignAuthnRequest = plan.EnableSignAuthnRequest.ValueBool()
	provider.ProviderUrl = plan.ProviderURL.ValueString()
	provider.HttpHeaders = httpHeaders
	provider.EmailRegex = plan.EmailRegex.ValueString()
	provider.EnableProxy = plan.EnableProxy.ValueBool()
	provider.EnablePkce = plan.EnablePkce.ValueBool()
	provider.SslMode = plan.SslMode.ValueString()
	if isConfigured(plan.RequireMessageAuthenticator) {
		provider.RequireMessageAuthenticator = plan.RequireMessageAuthenticator.ValueBool()
	}

	return diags
}

func (r *IdpResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan IdpResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	createdTime := plan.CreatedTime.ValueString()
	if createdTime == "" {
		createdTime = time.Now().UTC().Format(time.RFC3339)
	}

	provider := &casdoorsdk.Provider{}
	diags := idpPlanToSDK(ctx, provider, plan, IdpResourceModel{}, createdTime)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	ok, err := r.client.AddProvider(provider)
	if sdkError(&resp.Diagnostics, ok, err, fmt.Sprintf("creating provider %q", plan.Name.ValueString())) {
		return
	}

	// Read back the provider to get server-generated values.
	createdProvider, err := r.client.GetProvider(plan.Owner.ValueString() + "/" + plan.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Provider",
			fmt.Sprintf("Could not read provider %q after creation: %s", plan.Name.ValueString(), err),
		)
		return
	}

	if createdProvider != nil {
		plan.CreatedTime = types.StringValue(createdProvider.CreatedTime)
	}

	if plan.RequireMessageAuthenticator.IsUnknown() {
		plan.RequireMessageAuthenticator = types.BoolValue(provider.RequireMessageAuthenticator)
	}

	plan.ID = types.StringValue(plan.Owner.ValueString() + "/" + plan.Name.ValueString())
	resp.Diagnostics.Append(recordSecrets(ctx, resp.Private, req.Config, idpSecrets...)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *IdpResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state IdpResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	provider, err := r.client.GetProvider(state.Owner.ValueString() + "/" + state.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Provider",
			fmt.Sprintf("Could not read provider %q: %s", state.Name.ValueString(), err),
		)
		return
	}

	if provider == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	state.ID = types.StringValue(provider.Owner + "/" + provider.Name)
	state.Owner = types.StringValue(provider.Owner)
	state.Name = types.StringValue(provider.Name)
	state.CreatedTime = types.StringValue(provider.CreatedTime)
	state.DisplayName = types.StringValue(provider.DisplayName)
	state.Category = types.StringValue(provider.Category)
	state.Type = types.StringValue(provider.Type)
	state.SubType = types.StringValue(provider.SubType)
	state.Method = types.StringValue(provider.Method)
	state.ClientID = types.StringValue(provider.ClientId)
	secrets, secretDiags := newSecretReader(ctx, req.Private)
	resp.Diagnostics.Append(secretDiags...)
	state.ClientSecret = secrets.read("client_secret", state.ClientSecret, provider.ClientSecret)
	state.ClientID2 = types.StringValue(provider.ClientId2)
	state.ClientSecret2 = secrets.read("client_secret_2", state.ClientSecret2, provider.ClientSecret2)
	state.Cert = types.StringValue(provider.Cert)
	state.CustomAuthURL = types.StringValue(provider.CustomAuthUrl)
	state.CustomTokenURL = types.StringValue(provider.CustomTokenUrl)
	state.CustomUserInfoURL = types.StringValue(provider.CustomUserInfoUrl)
	state.CustomLogo = types.StringValue(provider.CustomLogo)
	state.Scopes = types.StringValue(provider.Scopes)
	state.Host = types.StringValue(provider.Host)
	state.Port = types.Int64Value(int64(provider.Port))
	state.DisableSSL = types.BoolValue(provider.DisableSsl)
	state.Title = types.StringValue(provider.Title)
	// Casdoor 4.x masks the content of WeChat and the metadata of Google Chat
	// providers.
	state.Content = secrets.read("content", state.Content, provider.Content)
	state.Receiver = types.StringValue(provider.Receiver)
	state.RegionID = types.StringValue(provider.RegionId)
	state.SignName = types.StringValue(provider.SignName)
	state.TemplateCode = types.StringValue(provider.TemplateCode)
	state.AppID = types.StringValue(provider.AppId)
	state.Endpoint = types.StringValue(provider.Endpoint)
	state.IntranetEndpoint = types.StringValue(provider.IntranetEndpoint)
	state.Domain = types.StringValue(provider.Domain)
	state.Bucket = types.StringValue(provider.Bucket)
	state.PathPrefix = types.StringValue(provider.PathPrefix)
	state.Metadata = secrets.read("metadata", state.Metadata, provider.Metadata)
	resp.Diagnostics.Append(secrets.save(ctx, resp.Private)...)
	state.IdP = types.StringValue(provider.IdP)
	state.IssuerURL = types.StringValue(provider.IssuerUrl)
	state.EnableSignAuthnRequest = types.BoolValue(provider.EnableSignAuthnRequest)
	state.ProviderURL = types.StringValue(provider.ProviderUrl)
	state.EmailRegex = types.StringValue(provider.EmailRegex)
	state.EnableProxy = types.BoolValue(provider.EnableProxy)
	state.EnablePkce = types.BoolValue(provider.EnablePkce)
	state.SslMode = types.StringValue(provider.SslMode)
	state.RequireMessageAuthenticator = types.BoolValue(provider.RequireMessageAuthenticator)

	if len(provider.HttpHeaders) > 0 {
		// Casdoor 4.x masks the values. One the state does not know stays
		// masked, so that the plan shows it being removed.
		known := state.HttpHeaders.Elements()
		for name, value := range provider.HttpHeaders {
			if prior, ok := known[name].(types.String); ok && value == maskedSecret && prior.ValueString() != "" {
				provider.HttpHeaders[name] = prior.ValueString()
			}
		}
		httpHeaders, diags := types.MapValueFrom(ctx, types.StringType, provider.HttpHeaders)
		resp.Diagnostics.Append(diags...)
		state.HttpHeaders = httpHeaders
	} else {
		state.HttpHeaders = types.MapValueMust(types.StringType, map[string]attr.Value{})
	}

	if len(provider.UserMapping) > 0 {
		userMapping, diags := types.MapValueFrom(ctx, types.StringType, provider.UserMapping)
		resp.Diagnostics.Append(diags...)
		state.UserMapping = userMapping
	} else {
		state.UserMapping = types.MapValueMust(types.StringType, map[string]attr.Value{})
	}

	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *IdpResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state IdpResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := plan.Owner.ValueString() + "/" + plan.Name.ValueString()
	provider, err := r.client.GetProvider(id)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Reading Provider",
			fmt.Sprintf("Could not read provider %q before update: %s", id, err),
		)
		return
	}
	if provider == nil {
		resp.Diagnostics.AddError(
			"Error Reading Provider",
			fmt.Sprintf("Provider %q not found before update", id),
		)
		return
	}

	resp.Diagnostics.Append(idpPlanToSDK(ctx, provider, plan, state, plan.CreatedTime.ValueString())...)
	if resp.Diagnostics.HasError() {
		return
	}

	ok, err := r.client.UpdateProvider(provider)
	if sdkError(&resp.Diagnostics, ok, err, fmt.Sprintf("updating provider %q", plan.Name.ValueString())) {
		return
	}

	if plan.RequireMessageAuthenticator.IsUnknown() {
		plan.RequireMessageAuthenticator = types.BoolValue(provider.RequireMessageAuthenticator)
	}

	plan.ID = types.StringValue(plan.Owner.ValueString() + "/" + plan.Name.ValueString())
	resp.Diagnostics.Append(recordSecrets(ctx, resp.Private, req.Config, idpSecrets...)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

// ModifyPlan shows that changing the type clears a content or metadata that
// Terraform does not know, because Casdoor does not return it.
func (r *IdpResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	var planType, stateType types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("type"), &planType)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("type"), &stateType)...)
	var record secretRecord
	_, diags := getPrivate(ctx, req.Private, privateSecrets, &record)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() || planType.Equal(stateType) {
		return
	}

	for _, attribute := range []string{"content", "metadata"} {
		var plan, state types.String
		resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root(attribute), &plan)...)
		resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root(attribute), &state)...)
		if plan.IsUnknown() || plan.ValueString() != "" || !state.IsNull() && !slices.Contains(record.Unmanaged, attribute) {
			continue
		}

		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root(attribute), "")...)
		resp.Diagnostics.AddAttributeWarning(path.Root(attribute), "Secret Will Be Cleared",
			fmt.Sprintf("Casdoor has a %s that was set outside Terraform and keeps it only for the type %q. "+
				"Changing the type clears it. Set %s to keep a value.", attribute, stateType.ValueString(), attribute))
	}
}

func (r *IdpResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state IdpResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	provider := &casdoorsdk.Provider{
		Owner: state.Owner.ValueString(),
		Name:  state.Name.ValueString(),
	}

	ok, err := r.client.DeleteProvider(provider)
	if sdkError(&resp.Diagnostics, ok, err, fmt.Sprintf("deleting provider %q", state.Name.ValueString())) {
		return
	}
}

func (r *IdpResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importStateOwnerName(ctx, req, resp)
}
