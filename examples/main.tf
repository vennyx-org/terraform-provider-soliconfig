terraform {
  required_providers {
    soliconfig = {
      source = "vennyx-org/soliconfig"
    }
  }
}

# The API key is an env-scoped soliconfig key (sc_...). Prefer supplying it via
# the SOLICONFIG_TOKEN environment variable instead of hardcoding it here.
provider "soliconfig" {
  # api_key  = "sc_..."                     # or export SOLICONFIG_TOKEN
  # endpoint = "https://api.soliconfig.com" # optional; this is the default
}

# Server-evaluated config parameters for the environment bound to the API key.
data "soliconfig_config" "app" {
  template_type   = "client"      # "client" (default) or "server"
  randomization_id = "tenant-123" # optional sticky bucketing id for rollouts/A-B
}

# Server-decrypted vault secrets. Requires a read/admin scoped key and a vault
# configured with requireApproval = false.
data "soliconfig_secret" "app" {
  org         = "org_123"
  environment = "env_123"
}

output "feature_flag" {
  value = lookup(data.soliconfig_config.app.values, "feature_x", "false")
}

output "config_version" {
  value = data.soliconfig_config.app.version
}

# Secret values are sensitive; reference them where a sensitive value is expected.
output "database_url" {
  value     = lookup(data.soliconfig_secret.app.values, "DATABASE_URL", null)
  sensitive = true
}
