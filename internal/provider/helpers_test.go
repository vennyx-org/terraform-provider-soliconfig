package provider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// schemaOf extracts the data source schema by invoking its Schema method.
func schemaOf(t *testing.T, ds datasource.DataSource) dschema.Schema {
	t.Helper()
	var resp datasource.SchemaResponse
	ds.Schema(context.Background(), datasource.SchemaRequest{}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", resp.Diagnostics)
	}
	return resp.Schema
}

// emptyState returns a null-initialized tfsdk.State for the data source schema,
// ready for the Read handler to populate.
func emptyState(t *testing.T, ds datasource.DataSource) tfsdk.State {
	t.Helper()
	s := schemaOf(t, ds)
	return tfsdk.State{
		Schema: s,
		Raw:    tftypes.NewValue(s.Type().TerraformType(context.Background()), nil),
	}
}

// buildConfig produces a tfsdk.Config populated from the given model.
func buildConfig(t *testing.T, ds datasource.DataSource, model any) tfsdk.Config {
	t.Helper()
	s := schemaOf(t, ds)
	// Populate via a State (which exposes Set), then reuse the Raw value.
	st := tfsdk.State{
		Schema: s,
		Raw:    tftypes.NewValue(s.Type().TerraformType(context.Background()), nil),
	}
	diags := st.Set(context.Background(), model)
	if diags.HasError() {
		t.Fatalf("build config diagnostics: %v", diags)
	}
	return tfsdk.Config{Schema: s, Raw: st.Raw}
}

// mapToGo converts a types.Map of strings into a Go map for assertions.
func mapToGo(t *testing.T, m types.Map) map[string]string {
	t.Helper()
	out := make(map[string]string, len(m.Elements()))
	diags := m.ElementsAs(context.Background(), &out, false)
	if diags.HasError() {
		t.Fatalf("map conversion diagnostics: %v", diags)
	}
	return out
}
