# terraform-provider-soliconfig

A Terraform provider for [soliconfig](https://soliconfig.com) that exposes
config parameters and vault secrets as read-only data sources, so you can wire
Infrastructure-as-Code directly to your soliconfig environment. It is built on
the [soliconfig Go SDK](https://github.com/vennyx-org/soliconfig-go).

> **v1 is read-only.** Only `data` sources are provided (config + secret
> reads). Managing config parameters from Terraform (`resource`) is planned for
> v2.

## Requirements

- Terraform >= 1.0
- Go >= 1.22 (to build from source)
- An env-scoped soliconfig API key (`sc_...`)

## Installation

### From the Terraform Registry (once published)

```hcl
terraform {
  required_providers {
    soliconfig = {
      source  = "vennyx-org/soliconfig"
      version = "~> 0.1"
    }
  }
}
```

### Local build with dev overrides

Build and install the provider binary, then point Terraform at it via a
`dev_overrides` block so `terraform plan`/`apply` use your local build (no
`terraform init` needed):

```sh
cd terraform-provider-soliconfig
go build -o terraform-provider-soliconfig .
```

`~/.terraformrc`:

```hcl
provider_installation {
  dev_overrides {
    "vennyx-org/soliconfig" = "/absolute/path/to/terraform-provider-soliconfig"
  }
  direct {}
}
```

## Provider configuration

```hcl
provider "soliconfig" {
  api_key  = "sc_..."                     # optional; falls back to SOLICONFIG_TOKEN
  endpoint = "https://api.soliconfig.com" # optional; this is the default
}
```

| Argument   | Required | Description                                                                                          |
| ---------- | -------- | ---------------------------------------------------------------------------------------------------- |
| `api_key`  | no\*     | Env-scoped soliconfig API key (`sc_...`). Sensitive. Falls back to the `SOLICONFIG_TOKEN` env var.   |
| `endpoint` | no       | API base URL. Defaults to `https://api.soliconfig.com`.                                               |

\* An API key must be provided via either `api_key` or `SOLICONFIG_TOKEN`.

## Data sources

### `soliconfig_config`

Server-evaluated config parameters for the environment bound to the API key.

```hcl
data "soliconfig_config" "app" {
  template_type    = "client"      # optional: "client" (default) or "server"
  randomization_id = "tenant-123"  # optional sticky bucketing id
}
```

| Attribute          | Type          | Description                                                          |
| ------------------ | ------------- | ------------------------------------------------------------------- |
| `template_type`    | string, input | `"client"` (default) or `"server"`.                                 |
| `randomization_id` | string, input | Optional sticky bucketing id for percentage rollouts / A-B rules.   |
| `version`          | number, out   | Published config version that was evaluated.                        |
| `values`           | map(string)   | Evaluated parameter values keyed by name (raw string form).         |

### `soliconfig_secret`

Server-decrypted vault secrets for an org environment. The `values` map is
marked **sensitive**.

```hcl
data "soliconfig_secret" "app" {
  org         = "org_123"
  environment = "env_123"
}
```

| Attribute     | Type          | Description                                          |
| ------------- | ------------- | ---------------------------------------------------- |
| `org`         | string, input | Organization id that owns the environment.           |
| `environment` | string, input | Environment id whose vault secrets are decrypted.    |
| `values`      | map(string)   | Decrypted secret values keyed by name. **Sensitive.** |

## Secret decryption prerequisites

The `soliconfig_secret` data source performs a **server-side decrypt**. Make
sure your setup satisfies all of the following, or the read will fail with an
actionable diagnostic:

- **Read/admin scoped `sc_` key.** An `encrypt-only` (write-only) key cannot
  decrypt and is rejected with HTTP 403.
- **`requireApproval = false` on the vault.** The provider does not perform the
  two-person approval dance; a vault that requires approval returns HTTP 409
  (`approval_required`).
- **Team plan or higher.** The Terraform integration surface is gated to Team+
  orgs; other plans get HTTP 402 (`integration_requires_plan`). The general
  CLI/SDK reads remain available on all plans.

## Example

See [`examples/main.tf`](./examples/main.tf) for a complete configuration using
both data sources and their outputs.
