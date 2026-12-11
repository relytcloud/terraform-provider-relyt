package resource

import (
	"context"
	"encoding/base64"
	"fmt"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"strings"
	"terraform-provider-relyt/internal/provider/client"
	"terraform-provider-relyt/internal/provider/common"
	"terraform-provider-relyt/internal/provider/model"
	"terraform-provider-relyt/internal/provider/resource/modifier"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ resource.Resource                = &DwsuExternalSchemaResource{}
	_ resource.ResourceWithConfigure   = &DwsuExternalSchemaResource{}
	_ resource.ResourceWithImportState = &DwsuExternalSchemaResource{}
)

// NewOrderResource is a helper function to simplify the provider implementation.
func NewDwsuExternalSchemaResource() resource.Resource {
	return &DwsuExternalSchemaResource{}
}

// orderResource is the resource implementation.
type DwsuExternalSchemaResource struct {
	RelytClientResource
}

// Metadata returns the resource type name.
func (r *DwsuExternalSchemaResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_dwsu_external_schema"
}

// Schema defines the schema for the resource.
func (r *DwsuExternalSchemaResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Version: 0,
		Attributes: map[string]schema.Attribute{
			"name":         schema.StringAttribute{Required: true, Description: "The name of the external schema. The schema name must be consistent with the name of the target schema that exists in the external catalog.\nNote that the combined length of the catalog and schema values must not exceed 127 characters."},
			"catalog":      schema.StringAttribute{Required: true, Description: "The name of the catalog.\nNote that the combined length of the catalog and schema values must not exceed 127 characters."},
			"database":     schema.StringAttribute{Required: true, Description: "The name of the database."},
			"table_format": schema.StringAttribute{Required: true, Description: "The table format of the external schema, e.g. `DELTA`. Case-insensitive: the service stores it lower-cased and the provider keeps the spelling you configured, so a value that differs only in case is not a change.", PlanModifiers: []planmodifier.String{modifier.GetStringIgnoreCaseModifier()}},
			//"table_format": schema.StringAttribute{Required: true, Description: "table_format"},
			"properties": schema.MapAttribute{
				ElementType: types.StringType,
				Required:    true,
				//Computed:    true,
				//Attributes: map[string]schema.Attribute{
				//	"metastore":                schema.StringAttribute{Computed: true, Optional: true, Description: "metastore", Default: stringdefault.StaticString("Glue")},
				//	"glue_access_control_mode": schema.StringAttribute{Computed: true, Optional: true, Description: "glue_access_control_mode", Default: stringdefault.StaticString("Lake Formation")},
				//	"glue_region":              schema.StringAttribute{Computed: true, Optional: true, Description: "glue_region", Default: stringdefault.StaticString("ap-east-1")},
				//	"s3_region":                schema.StringAttribute{Computed: true, Optional: true, Description: "s3_region", Default: stringdefault.StaticString("ap-east-1")},
				//},
				Description: "The properties of the schema."},
			"force_destroy": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(false),
				Description: "Drop the objects that depend on the schema when it is destroyed or replaced (`DROP SCHEMA ... CASCADE`). " +
					"Without it, destroying a schema that still has foreign tables fails. Dropping a foreign table removes only its mapping, " +
					"not the data in the external catalog, but CASCADE also drops anything that depends on those tables, such as views, " +
					"including views in other schemas. Changing this value only updates state. " +
					"Needs a service version that supports cascade on schema drop; older versions ignore it and the drop fails as before. Default `false`.",
			},
		},
	}
}

// Create a new resource.
func (r *DwsuExternalSchemaResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	externalSchema := model.DwsuExternalSchema{}
	diags := req.Plan.Get(ctx, &externalSchema)
	resp.Diagnostics.Append(diags...)
	dbClient := common.ParseAccessConfig(ctx, r.client, req.ProviderMeta, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	//properties := map[string]string{}
	dbSchema := client.Schema{
		Database:    externalSchema.Database.ValueStringPointer(),
		Catalog:     externalSchema.Catalog.ValueStringPointer(),
		Name:        externalSchema.Name.ValueStringPointer(),
		Properties:  externalSchema.Properties,
		TableFormat: externalSchema.TableFormat.ValueStringPointer(),
	}
	_, err := dbClient.CreateExternalSchema(ctx, dbSchema)
	if err != nil {
		resp.Diagnostics.AddError("Failed to create schema", "error to create schema:"+err.Error())
		return
	}
	resp.State.Set(ctx, externalSchema)
}

// Read resource information.
func (r *DwsuExternalSchemaResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	externalSchema := model.DwsuExternalSchema{}
	diags := req.State.Get(ctx, &externalSchema)
	resp.Diagnostics.Append(diags...)
	dbClient := common.ParseAccessConfig(ctx, r.client, req.ProviderMeta, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	dbSchema := client.Schema{
		Database:    externalSchema.Database.ValueStringPointer(),
		Catalog:     externalSchema.Catalog.ValueStringPointer(),
		Name:        externalSchema.Name.ValueStringPointer(),
		Properties:  externalSchema.Properties,
		TableFormat: externalSchema.TableFormat.ValueStringPointer(),
	}
	getExternalSchema, err := common.CommonRetry(ctx, func() (*client.SchemaMeta, error) {
		return dbClient.GetExternalSchema(ctx, dbSchema)
	})
	if err != nil {
		resp.Diagnostics.AddError("Failed to Read schema", "error to Read schema:"+err.Error())
		return
	}
	if getExternalSchema == nil {
		// Gone from the backend: drop it from state so the next plan offers to
		// recreate it. Erroring here would fail refresh, which blocks plan,
		// apply and destroy alike.
		resp.State.RemoveResource(ctx)
		return
	}
	if externalSchema.ForceDestroy.IsNull() {
		// Imported resources have no value yet; match the default so the
		// next plan shows no change.
		externalSchema.ForceDestroy = types.BoolValue(false)
	}
	if getExternalSchema.Properties == nil {
		externalSchema.Properties = map[string]*string{}
	} else {
		externalSchema.Properties = *getExternalSchema.Properties
	}
	// The service stores table_format lower-cased. Keep the spelling already in
	// state when the two only differ in case, otherwise every refresh rewrites
	// state and reports drift for a value nobody changed (#23). A missing prior
	// value (import) and a real change take the server value.
	if got := getExternalSchema.TableFormat; got == nil || externalSchema.TableFormat.IsNull() || !strings.EqualFold(*got, externalSchema.TableFormat.ValueString()) {
		externalSchema.TableFormat = types.StringPointerValue(got)
	}

	resp.State.Set(ctx, &externalSchema)
}

// Update updates the resource and sets the updated Terraform state on success.
func (r *DwsuExternalSchemaResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	plan := model.DwsuExternalSchema{}
	state := model.DwsuExternalSchema{}
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// force_destroy only matters to Delete, so a change to it alone is a
	// state update. Anything else still cannot be changed in place.
	if !onlyForceDestroyChanged(plan, state) {
		resp.Diagnostics.AddError("Not Support！", "schema not support update! please rollback your change")
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// onlyForceDestroyChanged reports whether plan and state agree on every
// attribute the service holds. table_format compares case-insensitively, as
// its plan modifier does.
func onlyForceDestroyChanged(plan, state model.DwsuExternalSchema) bool {
	if !plan.Name.Equal(state.Name) || !plan.Database.Equal(state.Database) || !plan.Catalog.Equal(state.Catalog) {
		return false
	}
	if plan.TableFormat.IsNull() != state.TableFormat.IsNull() ||
		!strings.EqualFold(plan.TableFormat.ValueString(), state.TableFormat.ValueString()) {
		return false
	}
	if len(plan.Properties) != len(state.Properties) {
		return false
	}
	for k, pv := range plan.Properties {
		sv, ok := state.Properties[k]
		if !ok || (pv == nil) != (sv == nil) || (pv != nil && *pv != *sv) {
			return false
		}
	}
	return true
}

// dropSchemaErrorHint adds what to do next when the drop failed because the
// schema still has dependent objects.
func dropSchemaErrorHint(msg string, forceDestroy bool) string {
	if !strings.Contains(msg, "depend on it") {
		return ""
	}
	if forceDestroy {
		return "\n\nforce_destroy is set but the service did not drop the dependent objects: " +
			"it may not support cascade on schema drop yet. Drop the dependent objects by hand and retry."
	}
	return "\n\nThe schema still has dependent objects such as foreign tables. Set force_destroy = true " +
		"(and apply it) to drop them with the schema, or drop them by hand and retry."
}

// Delete deletes the resource and removes the Terraform state on success.
func (r *DwsuExternalSchemaResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	externalSchema := model.DwsuExternalSchema{}
	diags := req.State.Get(ctx, &externalSchema)
	resp.Diagnostics.Append(diags...)
	dbClient := common.ParseAccessConfig(ctx, r.client, req.ProviderMeta, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	dbSchema := client.Schema{
		Database:    externalSchema.Database.ValueStringPointer(),
		Catalog:     externalSchema.Catalog.ValueStringPointer(),
		Name:        externalSchema.Name.ValueStringPointer(),
		Properties:  externalSchema.Properties,
		TableFormat: externalSchema.TableFormat.ValueStringPointer(),
	}
	forceDestroy := externalSchema.ForceDestroy.ValueBool()
	if forceDestroy {
		dbSchema.Cascade = &forceDestroy
	}

	getExternalSchema, err := common.CommonRetry(ctx, func() (*client.SchemaMeta, error) {
		return dbClient.GetExternalSchema(ctx, dbSchema)
	})
	if err != nil {
		resp.Diagnostics.AddError("Failed to read schema", "error to read schema before drop! :"+err.Error())
		return
	}
	if getExternalSchema == nil {
		return
	}

	succ, err := common.CommonRetry(ctx, func() (*bool, error) {
		dropSchema, err := dbClient.DropSchema(ctx, dbSchema)
		return &dropSchema, err
	})
	if err != nil || succ == nil || *succ != true {
		msg := "drop schema return false"
		if err != nil {
			msg = err.Error()
		}
		resp.Diagnostics.AddError("Failed to drop schema", "error to drop schema:"+msg+dropSchemaErrorHint(msg, forceDestroy))
		return
	}
}

func (r *DwsuExternalSchemaResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Retrieve import ID and save to id attribute
	//resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)

	// Retrieve import ID and save to id attribute
	idParts := strings.Split(req.ID, ",")
	if !(len(idParts) == 3 || len(idParts) == 4) {
		resp.Diagnostics.AddError(
			"Unexpected Import Identifier",
			fmt.Sprintf("Expected import identifier with format: database,catalog,name or base64,endcode_database,encode_catalog,encode_name. Got: %q", req.ID),
		)
		return
	}
	if len(idParts) == 4 && "base64" != idParts[0] {
		resp.Diagnostics.AddError(
			"Unexpected Import Identifier",
			fmt.Sprintf("base64 formate ID must start with base64. Got: %q", req.ID),
		)
		return
	}
	ids := []string{idParts[0], idParts[1], idParts[2]}
	if len(idParts) == 4 {
		//base64解码
		for i := 0; i < 3; i++ {
			encodedStr := idParts[i+1]
			decodedBytes, err := base64.StdEncoding.DecodeString(encodedStr)
			if err != nil {
				resp.Diagnostics.AddError(
					"Unexpected Import Identifier",
					fmt.Sprintf("base64 format error: %q", encodedStr),
				)
				return
			}
			ids[i] = string(decodedBytes)
		}
	}
	database := ids[0]
	catalog := ids[1]
	name := ids[2]

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("database"), database)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("catalog"), catalog)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), name)...)
}
