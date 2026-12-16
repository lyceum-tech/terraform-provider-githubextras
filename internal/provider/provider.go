// Package provider implements a Terraform provider for the GitHub settings that
// the official provider doesn't support.
package provider

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/google/go-github/v93/github"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type githubextrasProvider struct {
	version string
}

type providerModel struct {
	Owner types.String `tfsdk:"owner"`
}

// providerData is what the provider passes to its resources.
type providerData struct {
	client *github.Client
	owner  string
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &githubextrasProvider{version: version}
	}
}

func (p *githubextrasProvider) Metadata(
	_ context.Context,
	_ provider.MetadataRequest,
	resp *provider.MetadataResponse,
) {
	resp.TypeName = "githubextras"
	resp.Version = p.version
}

func (p *githubextrasProvider) Schema(
	_ context.Context,
	_ provider.SchemaRequest,
	resp *provider.SchemaResponse,
) {
	resp.Schema = schema.Schema{
		Description: "Manages GitHub settings that the official provider doesn't support. " +
			"Takes its token from GITHUB_TOKEN, or else from the GitHub CLI's login.",
		Attributes: map[string]schema.Attribute{
			"owner": schema.StringAttribute{
				Description: "The organisation or user that owns the repositories.",
				Required:    true,
			},
		},
	}
}

func (p *githubextrasProvider) Configure(
	ctx context.Context,
	req provider.ConfigureRequest,
	resp *provider.ConfigureResponse,
) {
	var config providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	token, err := githubToken(ctx)
	if err != nil {
		resp.Diagnostics.AddError("No GitHub token", err.Error())
		return
	}

	client, err := github.NewClient(
		github.WithAuthToken(token),
		github.WithUserAgent("terraform-provider-githubextras/"+p.version),
	)
	if err != nil {
		resp.Diagnostics.AddError("Failed to create the GitHub client", err.Error())
		return
	}

	resp.ResourceData = &providerData{
		client: client,
		owner:  config.Owner.ValueString(),
	}
}

func (p *githubextrasProvider) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		newPullRequestCreationPolicyResource,
	}
}

func (p *githubextrasProvider) DataSources(context.Context) []func() datasource.DataSource {
	return nil
}

func githubToken(ctx context.Context) (string, error) {
	if token := os.Getenv("GITHUB_TOKEN"); token != "" {
		return token, nil
	}

	out, err := exec.CommandContext(ctx, "gh", "auth", "token", "--hostname", "github.com").Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			err = errors.New(strings.TrimSpace(string(exitErr.Stderr)))
		}
		return "", fmt.Errorf("GITHUB_TOKEN is not set and `gh auth token` failed: %w", err)
	}

	return strings.TrimSpace(string(out)), nil
}
