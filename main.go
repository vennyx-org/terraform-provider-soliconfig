// terraform-provider-soliconfig serves the soliconfig Terraform provider, which
// exposes soliconfig config parameters and vault secrets as read-only data
// sources on top of the soliconfig Go SDK.
package main

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"github.com/vennyx-org/terraform-provider-soliconfig/internal/provider"
)

// version is set at build/release time via -ldflags. It defaults to "dev" for
// local builds and dev_overrides usage.
var version = "dev"

func main() {
	var debug bool
	flag.BoolVar(&debug, "debug", false, "set to true to run the provider with support for debuggers like delve")
	flag.Parse()

	opts := providerserver.ServeOpts{
		// Registry address; used by terraform to resolve source "soliconfig/soliconfig".
		Address: "registry.terraform.io/vennyx-org/soliconfig",
		Debug:   debug,
	}

	if err := providerserver.Serve(context.Background(), provider.New(version), opts); err != nil {
		log.Fatal(err.Error())
	}
}
