package provider

import (
	"context"
	"errors"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	soliconfig "github.com/vennyx-org/soliconfig-go"
)

// Ensure the data source satisfies the framework interfaces.
var (
	_ datasource.DataSource              = (*configDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*configDataSource)(nil)
)

// configDataSource reads an evaluated soliconfig config template.
type configDataSource struct {
	client *soliconfig.Client
}

// NewConfigDataSource is the data source factory.
func NewConfigDataSource() datasource.DataSource {
	return &configDataSource{}
}

// configDataSourceModel maps the soliconfig_config schema.
type configDataSourceModel struct {
	TemplateType    types.String `tfsdk:"template_type"`
	RandomizationID types.String `tfsdk:"randomization_id"`
	Version         types.Int64  `tfsdk:"version"`
	Values          types.Map    `tfsdk:"values"`
}

func (d *configDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_config"
}

func (d *configDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Server-evaluated soliconfig config parameters for the environment bound to the provider API key.",
		Attributes: map[string]schema.Attribute{
			"template_type": schema.StringAttribute{
				Optional:    true,
				Description: "Config template to evaluate: \"client\" (default) or \"server\".",
			},
			"randomization_id": schema.StringAttribute{
				Optional: true,
				Description: "Sticky bucketing id used for percentage rollouts and A/B conditions. " +
					"Optional; defaults to the data source address when unset.",
			},
			"version": schema.Int64Attribute{
				Computed:    true,
				Description: "Published config version that was evaluated.",
			},
			"values": schema.MapAttribute{
				Computed:    true,
				ElementType: types.StringType,
				Description: "Evaluated parameter values keyed by parameter name (raw string representation).",
			},
		},
	}
}

func (d *configDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *configDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data configDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	templateType := soliconfig.TemplateClient
	if !data.TemplateType.IsNull() && data.TemplateType.ValueString() != "" {
		templateType = data.TemplateType.ValueString()
	}

	// randomization_id is required by the server-side eval context; default it to
	// a stable placeholder so a bare config read still resolves default values.
	randomizationID := "terraform"
	if !data.RandomizationID.IsNull() && data.RandomizationID.ValueString() != "" {
		randomizationID = data.RandomizationID.ValueString()
	}

	cfg, err := d.client.FetchConfig(ctx, soliconfig.FetchConfigParams{
		Context:      soliconfig.EvalContext{RandomizationID: randomizationID},
		TemplateType: templateType,
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to read soliconfig config", describeAPIError(err))
		return
	}

	values := make(map[string]string, len(cfg.Evaluated))
	for k, v := range cfg.Evaluated {
		values[k] = v.Value
	}

	valuesMap, diags := types.MapValueFrom(ctx, types.StringType, values)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	data.Version = types.Int64Value(int64(cfg.Version))
	data.Values = valuesMap

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// describeAPIError renders a soliconfig *APIError into an actionable diagnostic
// detail, and falls back to the raw error otherwise.
func describeAPIError(err error) string {
	var apiErr *soliconfig.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.Code {
		case "integration_requires_plan":
			return "The soliconfig org must be on a Team plan or higher to use the Terraform " +
				"integration surface (HTTP 402, code integration_requires_plan)."
		case "approval_required":
			return "This vault requires manual approval to decrypt (HTTP 409, code approval_required). " +
				"The Terraform provider only supports environments with requireApproval=false."
		}
		if apiErr.Code != "" {
			return fmt.Sprintf("soliconfig API error (HTTP %d, code %s): %s", apiErr.StatusCode, apiErr.Code, apiErr.Message)
		}
		return fmt.Sprintf("soliconfig API error (HTTP %d): %s", apiErr.StatusCode, apiErr.Message)
	}
	return err.Error()
}
