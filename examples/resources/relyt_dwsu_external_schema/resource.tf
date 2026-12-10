

resource "relyt_dwsu_external_schema" "ex_schema" {
  name          = "external"
  database      = "your_database_name"
  catalog       = "your_catalog_name"
  table_format  = "DELTA"
  # Drop the schema's foreign tables (and anything depending on them) on destroy/replace.
  force_destroy = true
  properties = {
    "metastore.type"           = "glue"
    "glue.region"              = "us-east-1"
    "s3.region"                = "us-east-1"
    "glue.access-control.mode" = "lake-formation"
  }
}