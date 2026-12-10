package resource

import (
	"context"
	"strings"
	"testing"

	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"terraform-provider-relyt/internal/provider/model"
)

func strp(s string) *string { return &s }

func externalSchemaModel() model.DwsuExternalSchema {
	return model.DwsuExternalSchema{
		Name:         types.StringValue("s"),
		Database:     types.StringValue("db"),
		Catalog:      types.StringValue("cat"),
		TableFormat:  types.StringValue("DELTA"),
		Properties:   map[string]*string{"metastore.type": strp("glue")},
		ForceDestroy: types.BoolValue(false),
	}
}

func TestOnlyForceDestroyChanged(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(plan *model.DwsuExternalSchema)
		want   bool
	}{
		{"force_destroy toggled", func(p *model.DwsuExternalSchema) { p.ForceDestroy = types.BoolValue(true) }, true},
		{"table_format differs only in case", func(p *model.DwsuExternalSchema) { p.TableFormat = types.StringValue("delta") }, true},
		{"name changed", func(p *model.DwsuExternalSchema) { p.Name = types.StringValue("other") }, false},
		{"database changed", func(p *model.DwsuExternalSchema) { p.Database = types.StringValue("other") }, false},
		{"catalog changed", func(p *model.DwsuExternalSchema) { p.Catalog = types.StringValue("other") }, false},
		{"table_format changed", func(p *model.DwsuExternalSchema) { p.TableFormat = types.StringValue("ICEBERG") }, false},
		{"property value changed", func(p *model.DwsuExternalSchema) { p.Properties = map[string]*string{"metastore.type": strp("hive")} }, false},
		{"property added", func(p *model.DwsuExternalSchema) { p.Properties["s3.region"] = strp("us-east-1") }, false},
		{"property removed", func(p *model.DwsuExternalSchema) { p.Properties = map[string]*string{} }, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			state := externalSchemaModel()
			plan := externalSchemaModel()
			c.mutate(&plan)
			if got := onlyForceDestroyChanged(plan, state); got != c.want {
				t.Fatalf("onlyForceDestroyChanged = %v, want %v", got, c.want)
			}
		})
	}
}

func TestDropSchemaErrorHint(t *testing.T) {
	dependErr := "ERROR: cannot drop schema cat.s because other objects depend on it"
	if h := dropSchemaErrorHint("timeout", false); h != "" {
		t.Fatalf("unrelated error got a hint: %q", h)
	}
	if h := dropSchemaErrorHint(dependErr, false); !strings.Contains(h, "force_destroy = true") {
		t.Fatalf("hint without force_destroy should suggest it, got %q", h)
	}
	if h := dropSchemaErrorHint(dependErr, true); !strings.Contains(h, "may not support cascade") {
		t.Fatalf("hint with force_destroy should point at the service version, got %q", h)
	}
}

// Update goes through the real schema: a force_destroy-only change is applied
// to state as planned; any other change is still refused.
func TestExternalSchemaUpdate(t *testing.T) {
	ctx := context.Background()
	r := &DwsuExternalSchemaResource{}
	schemaResp := &fwresource.SchemaResponse{}
	r.Schema(ctx, fwresource.SchemaRequest{}, schemaResp)
	sch := schemaResp.Schema

	toObject := func(m model.DwsuExternalSchema) tfsdk.State {
		st := tfsdk.State{Schema: sch, Raw: tftypes.NewValue(sch.Type().TerraformType(ctx), nil)}
		if d := st.Set(ctx, &m); d.HasError() {
			t.Fatalf("set: %v", d)
		}
		return st
	}

	t.Run("force_destroy only", func(t *testing.T) {
		state := externalSchemaModel()
		plan := externalSchemaModel()
		plan.ForceDestroy = types.BoolValue(true)
		req := fwresource.UpdateRequest{State: toObject(state), Plan: tfsdk.Plan(toObject(plan))}
		resp := &fwresource.UpdateResponse{State: toObject(state)}
		r.Update(ctx, req, resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("unexpected error: %v", resp.Diagnostics)
		}
		got := model.DwsuExternalSchema{}
		resp.State.Get(ctx, &got)
		if !got.ForceDestroy.ValueBool() {
			t.Fatalf("force_destroy not applied to state")
		}
		if !resp.State.Raw.Equal(req.Plan.Raw) {
			t.Fatalf("applied state differs from plan")
		}
	})

	t.Run("other change refused", func(t *testing.T) {
		state := externalSchemaModel()
		plan := externalSchemaModel()
		plan.ForceDestroy = types.BoolValue(true)
		plan.Name = types.StringValue("other")
		req := fwresource.UpdateRequest{State: toObject(state), Plan: tfsdk.Plan(toObject(plan))}
		resp := &fwresource.UpdateResponse{State: toObject(state)}
		r.Update(ctx, req, resp)
		if !resp.Diagnostics.HasError() {
			t.Fatalf("expected an error for a name change")
		}
	})
}
