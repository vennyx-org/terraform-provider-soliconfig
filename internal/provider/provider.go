package provider

import (
	"context"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	soliconfig "github.com/vennyx-org/soliconfig-go"
)

// envTokenVar is the environment variable consulted when api_key is not set in
// provider config.
const envTokenVar = "SOLICONFIG_TOKEN"

// Ensure soliconfigProvider satisfies the provider.Provider interface.
var _ provider.Provider = (*soliconfigProvider)(nil)

// soliconfigProvider is the soliconfig Terraform provider implementation.
type soliconfigProvider struct {
	// version is the provider version, injected by the release build.
	version string
}

// New returns a provider factory for the given version, suitable for
// providerserver.Serve.
func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &soliconfigProvider{version: version}
	}
}

// soliconfigProviderModel maps the provider configuration block.
type soliconfigProviderModel struct {
	APIKey   types.String `tfsdk:"api_key"`
	Endpoint types.String `tfsdk:"endpoint"`
}

func (p *soliconfigProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "soliconfig"
	resp.Version = p.version
}

func (p *soliconfigProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Read soliconfig config parameters and vault secrets as Terraform data sources.",
		Attributes: map[string]schema.Attribute{
			"api_key": schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				Description: "Env-scoped soliconfig API key (sc_...). May also be supplied via the " +
					envTokenVar + " environment variable. For soliconfig_secret decryption the key " +
					"must have read or admin scope (not encrypt-only).",
			},
			"endpoint": schema.StringAttribute{
				Optional:    true,
				Description: "soliconfig API base URL. Defaults to " + soliconfig.DefaultBaseURL + ".",
			},
		},
	}
}

func (p *soliconfigProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config soliconfigProviderModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// api_key: explicit config wins, else fall back to the environment variable.
	apiKey := os.Getenv(envTokenVar)
	if !config.APIKey.IsNull() && !config.APIKey.IsUnknown() {
		apiKey = config.APIKey.ValueString()
	}

	if apiKey == "" {
		resp.Diagnostics.AddAttributeError(
			path.Root("api_key"),
			"Missing soliconfig API key",
			"An API key must be set via the provider \"api_key\" attribute or the "+
				envTokenVar+" environment variable.",
		)
		return
	}

	// Identify the Terraform integration surface to the server: this User-Agent carries
	// the "terraform-provider-soliconfig" marker the API gates on (Team+ tier gate, 402
	// integration_requires_plan). The bare Go SDK User-Agent is appended for telemetry.
	version := p.version
	if version == "" {
		version = "dev"
	}
	opts := []soliconfig.Option{
		soliconfig.WithUserAgent("terraform-provider-soliconfig/" + version + " " + soliconfig.DefaultUserAgent),
	}
	if !config.Endpoint.IsNull() && !config.Endpoint.IsUnknown() && config.Endpoint.ValueString() != "" {
		opts = append(opts, soliconfig.WithBaseURL(config.Endpoint.ValueString()))
	}

	client := soliconfig.New(apiKey, opts...)

	// Share the client with the data sources.
	resp.DataSourceData = client
	resp.ResourceData = client
}

func (p *soliconfigProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewConfigDataSource,
		NewSecretDataSource,
	}
}

func (p *soliconfigProvider) Resources(_ context.Context) []func() resource.Resource {
	// v1 is read-only (data sources only); config-writing resources are v2.
	return nil
}
