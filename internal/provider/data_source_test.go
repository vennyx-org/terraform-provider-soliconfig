package provider

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	soliconfig "github.com/vennyx-org/soliconfig-go"
)

// newTestClient wires a soliconfig SDK client at the test server URL.
func newTestClient(baseURL string) *soliconfig.Client {
	return soliconfig.New("sc_test_key", soliconfig.WithBaseURL(baseURL))
}

func TestConfigDataSourceRead(t *testing.T) {
	var gotPath, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		gotBody = string(raw)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"version": 7,
			"evaluated": {
				"feature_x": {"value": "true", "valueType": "boolean", "source": "default"},
				"max_items": {"value": "42", "valueType": "number", "source": "conditional", "matchedCondition": "beta"}
			}
		}`))
	}))
	defer srv.Close()

	ds := &configDataSource{client: newTestClient(srv.URL)}

	// Exercise Read via a hand-built request/response using the framework state.
	resp := &datasource.ReadResponse{State: emptyState(t, ds)}
	req := datasource.ReadRequest{Config: buildConfig(t, ds, configDataSourceModel{
		TemplateType:    types.StringValue("server"),
		RandomizationID: types.StringValue("tenant-123"),
		Values:          types.MapNull(types.StringType),
	})}

	ds.Read(context.Background(), req, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if gotPath != "/v1/agent/config/fetch" {
		t.Errorf("path = %q, want /v1/agent/config/fetch", gotPath)
	}
	if gotBody == "" || !containsAll(gotBody, `"randomizationId":"tenant-123"`, `"templateType":"server"`) {
		t.Errorf("request body = %q, missing expected fields", gotBody)
	}

	var out configDataSourceModel
	resp.Diagnostics.Append(resp.State.Get(context.Background(), &out)...)
	if resp.Diagnostics.HasError() {
		t.Fatalf("state get diagnostics: %v", resp.Diagnostics)
	}
	if out.Version.ValueInt64() != 7 {
		t.Errorf("version = %d, want 7", out.Version.ValueInt64())
	}
	values := mapToGo(t, out.Values)
	if values["feature_x"] != "true" {
		t.Errorf("feature_x = %q, want true", values["feature_x"])
	}
	if values["max_items"] != "42" {
		t.Errorf("max_items = %q, want 42", values["max_items"])
	}
}

func TestConfigDataSourceReadAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusPaymentRequired)
		_, _ = w.Write([]byte(`{"code": "integration_requires_plan"}`))
	}))
	defer srv.Close()

	ds := &configDataSource{client: newTestClient(srv.URL)}
	resp := &datasource.ReadResponse{State: emptyState(t, ds)}
	req := datasource.ReadRequest{Config: buildConfig(t, ds, configDataSourceModel{Values: types.MapNull(types.StringType)})}

	ds.Read(context.Background(), req, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected error diagnostics, got none")
	}
	detail := resp.Diagnostics.Errors()[0].Detail()
	if !containsAll(detail, "Team plan") {
		t.Errorf("detail = %q, want plan-gate message", detail)
	}
}

func TestSecretDataSourceRead(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"version": 5,
			"values": {"DATABASE_URL": "postgres://x", "TOKEN": "abc"}
		}`))
	}))
	defer srv.Close()

	ds := &secretDataSource{client: newTestClient(srv.URL)}
	resp := &datasource.ReadResponse{State: emptyState(t, ds)}
	req := datasource.ReadRequest{Config: buildConfig(t, ds, secretDataSourceModel{
		Org:         types.StringValue("org_9"),
		Environment: types.StringValue("env_9"),
		Values:      types.MapNull(types.StringType),
	})}

	ds.Read(context.Background(), req, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if gotPath != "/v1/orgs/org_9/environments/env_9/vault/decrypt" {
		t.Errorf("path = %q, unexpected", gotPath)
	}

	var out secretDataSourceModel
	resp.Diagnostics.Append(resp.State.Get(context.Background(), &out)...)
	if resp.Diagnostics.HasError() {
		t.Fatalf("state get diagnostics: %v", resp.Diagnostics)
	}
	values := mapToGo(t, out.Values)
	if values["DATABASE_URL"] != "postgres://x" || values["TOKEN"] != "abc" {
		t.Errorf("values = %v, unexpected", values)
	}
}

func TestSecretDataSourceReadForbidden(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error": "encrypt-only key"}`))
	}))
	defer srv.Close()

	ds := &secretDataSource{client: newTestClient(srv.URL)}
	resp := &datasource.ReadResponse{State: emptyState(t, ds)}
	req := datasource.ReadRequest{Config: buildConfig(t, ds, secretDataSourceModel{
		Org:         types.StringValue("org_9"),
		Environment: types.StringValue("env_9"),
		Values:      types.MapNull(types.StringType),
	})}

	ds.Read(context.Background(), req, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected error diagnostics, got none")
	}
	detail := resp.Diagnostics.Errors()[0].Detail()
	if !containsAll(detail, "HTTP 403") {
		t.Errorf("detail = %q, want HTTP 403", detail)
	}
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		found := false
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
