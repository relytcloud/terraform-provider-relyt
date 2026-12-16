---
page_title: "Update an external schema after the external catalog renames it"
subcategory: "Guides"
description: |-
  How to point relyt_dwsu_external_schema at a new name with Terraform after the database in the external catalog was renamed, including when the schema was created without force_destroy.
---

# Update an external schema after the external catalog renames it

## When to use this guide

- A database in the external catalog (for example Glue) was renamed, and the external schema in the data warehouse must point at the new name.
- The `relyt_dwsu_external_schema` resource was created without `force_destroy`.
- The old schema already has foreign tables, so replacing it fails at the delete step with `cannot drop schema … because other objects depend on it`.

An external schema can't be changed in place: after you change `name` or `catalog`, the plan shows an in-place update and the apply fails with `Not Support！ schema not support update!`. Renaming means dropping the old schema and creating a new one, that is, a replace with `-replace`.

Dropping the old schema needs a cascade drop (`DROP SCHEMA … CASCADE`). At delete time the provider reads `force_destroy` from the Terraform state, not from the configuration you just edited, so the flag must be applied on its own first to get it into state. That is why this takes two applies.

## Prerequisites

1. Terraform provider **1.8.0** or later.
2. The service in your instance's region supports cascade on schema drop. Contact support if you're not sure.
3. An Extreme DPS is available on the instance.

## What this changes (check before you start)

- **Dropped:** the mappings of every foreign table in the old schema, and the views that depend on those foreign tables, **including views in other schemas**.
- **Not dropped:** the data in the external catalog. A foreign table is only a mapping; only the mapping is dropped.
- **Brief outage:** between dropping the old schema and creating the new one, queries on these foreign tables fail. Pick a quiet time.

## Step 0: check for dependent views

Before you start, check whether any view references a foreign table in the old schema, including views in other schemas. If there are any, save their definitions: the cascade drop removes them too, and you'll recreate them against the new name once the new schema exists.

## Step 1: upgrade the provider

```terraform
terraform {
  required_providers {
    relyt = {
      source  = "relytcloud/relyt"
      version = ">= 1.8.0"
    }
  }
}
```

```shell
terraform init -upgrade
```

## Step 2: add `force_destroy` alone and apply

In this step add **only** `force_destroy = true`. Keep `name` and `catalog` at their old values:

```terraform
resource "relyt_dwsu_external_schema" "ex_schema" {
  name          = "<old name>"   # not changed yet
  catalog       = "<catalog>"
  database      = "<database>"
  table_format  = "DELTA"
  force_destroy = true           # added
  properties = {
    # unchanged
  }
}
```

```shell
terraform plan
terraform apply
```

The plan should show a single in-place update, `~ force_destroy = false -> true`, and the summary `0 to add, 1 to change, 0 to destroy`. This step only writes the Terraform state: it makes no service call and doesn't touch the data warehouse. If the plan shows any other change, stop and find out why.

## Step 3: set the new name and replace

Change `name` (or `catalog`) to the new name in the external catalog. It must match the actual name there. Keep `force_destroy = true`:

```terraform
  name          = "<new name>"
  force_destroy = true
```

Then run with `-replace`:

```shell
terraform plan  -replace=relyt_dwsu_external_schema.ex_schema
terraform apply -replace=relyt_dwsu_external_schema.ex_schema
```

The plan should say `will be replaced, as requested`, with the summary `1 to add, 0 to change, 1 to destroy`. Terraform first drops the old schema with cascade, using the values in state, and then creates the new schema from the configuration.

## Step 4: verify and clean up

1. In the data warehouse, check that the new schema exists and can query tables in the external catalog, and that the old schema is gone.
2. Recreate the views saved in step 0, changing references to the old schema name to the new one.
3. Run `terraform plan` again; it should report `No changes`.

You can leave `force_destroy = true` in the configuration, so later deletes or replaces of this schema don't need step 2. To be stricter about deletes, set it back to `false` and apply; that also only updates state.

## Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| `Not Support！ schema not support update!` | `name` or `catalog` changed without `-replace`, or another field changed together with `force_destroy` in step 2 | Do steps 2 and 3 separately, and rename only with `-replace` |
| The delete fails with `depend on it` and a hint to set `force_destroy = true` and apply first | Step 2 was skipped, or `force_destroy` and the rename were in the same apply (the delete used the old value `false` from state) | Nothing was dropped. Do step 2, then run step 3 again |
| `force_destroy is set but the service did not drop the dependent objects` | The service in your region doesn't support cascade yet | Contact support |
| `DPS_AVAILABLE_EXTREME_DPS_NOT_FOUND` | No Extreme DPS is available on the instance | Start an Extreme DPS and retry |
| The old schema was dropped but creating the new one failed | The new name doesn't match the external catalog, or access to the catalog (permissions, network) failed | Fix the configuration and run `terraform apply`; it only creates the schema |
