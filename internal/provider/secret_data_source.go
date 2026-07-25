package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	soliconfig "github.com/vennyx-org/soliconfig-go"
)

// Ensure the data source satisfies the framework interfaces.
var (
	_ datasource.DataSource              = (*secretDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*secretDataSource)(nil)
)

// secretDataSource reads server-decrypted vault secrets.
type secretDataSource struct {
	client *soliconfig.Client
}

// NewSecretDataSource is the data source factory.
func NewSecretDataSource() datasource.DataSource {
	return &secretDataSource{}
}

// secretDataSourceModel maps the soliconfig_secret schema.
type secretDataSourceModel struct {
	Org         types.String `tfsdk:"org"`
	Environment types.String `tfsdk:"environment"`
	Values      types.Map    `tfsdk:"values"`
}

func (d *secretDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_secret"
}

func (d *secretDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Server-decrypted soliconfig vault secrets for an org environment. " +
			"Requires a read/admin scoped API key and a vault with requireApproval=false.",
		Attributes: map[string]schema.Attribute{
			"org": schema.StringAttribute{
				Required:    true,
				Description: "Organization id that owns the environment.",
			},
			"environment": schema.StringAttribute{
				Required:    true,
				Description: "Environment id whose vault secrets are decrypted.",
			},
			"values": schema.MapAttribute{
				Computed:    true,
				Sensitive:   true,
				ElementType: types.StringType,
				Description: "Decrypted secret values keyed by name. Marked sensitive.",
			},
		},
	}
}

func (d *secretDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*soliconfig.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected provider data type",
			fmt.Sprintf("Expected *soliconfig.Client, got %T. This is a provider bug.", req.ProviderData),
		)
		return
	}
	d.client = client
}

func (d *secretDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data secretDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	values, err := d.client.DecryptSecrets(ctx, data.Org.ValueString(), data.Environment.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to read soliconfig secrets", describeAPIError(err))
		return
	}

	valuesMap, diags := types.MapValueFrom(ctx, types.StringType, values)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	data.Values = valuesMap

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
