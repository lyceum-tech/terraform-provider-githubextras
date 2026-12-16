package main

import (
	"context"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"github.com/lyceum-tech/terraform-provider-githubextras/internal/provider"
)

// version is set by the release build.
var version = "dev"

func main() {
	err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		Address: "registry.opentofu.org/lyceum-tech/githubextras",
	})
	if err != nil {
		log.Fatal(err)
	}
}
