package provider

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/go-github/v93/github"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	policyAll               = "all"
	policyCollaboratorsOnly = "collaborators_only"
)

var (
	_ resource.ResourceWithConfigure   = &pullRequestCreationPolicyResource{}
	_ resource.ResourceWithImportState = &pullRequestCreationPolicyResource{}
)

type pullRequestCreationPolicyResource struct {
	data *providerData
}

type pullRequestCreationPolicyModel struct {
	Repository types.String `tfsdk:"repository"`
	Policy     types.String `tfsdk:"policy"`
}

func newPullRequestCreationPolicyResource() resource.Resource {
	return &pullRequestCreationPolicyResource{}
}

func (r *pullRequestCreationPolicyResource) Metadata(
	_ context.Context,
	req resource.MetadataRequest,
	resp *resource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_repository_pull_request_creation_policy"
}

func (r *pullRequestCreationPolicyResource) Schema(
	_ context.Context,
	_ resource.SchemaRequest,
	resp *resource.SchemaResponse,
) {
	resp.Schema = schema.Schema{
		Description: "Sets who can open pull requests in a repository. " +
			"Destroying it lets everyone open them again, which is GitHub's default.",
		Attributes: map[string]schema.Attribute{
			"repository": schema.StringAttribute{
				Description:   "The name of the repository, without its owner.",
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"policy": schema.StringAttribute{
				Description: "Either `all` or `collaborators_only`.",
				Required:    true,
				Validators:  []validator.String{stringvalidator.OneOf(policyAll, policyCollaboratorsOnly)},
			},
		},
	}
}

func (r *pullRequestCreationPolicyResource) Configure(
	_ context.Context,
	req resource.ConfigureRequest,
	resp *resource.ConfigureResponse,
) {
	// Terraform also calls this before it has configured the provider.
	if req.ProviderData == nil {
		return
	}

	data, ok := req.ProviderData.(*providerData)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("got %T", req.ProviderData))
		return
	}

	r.data = data
}

func (r *pullRequestCreationPolicyResource) Create(
	ctx context.Context,
	req resource.CreateRequest,
	resp *resource.CreateResponse,
) {
	var plan pullRequestCreationPolicyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.setPolicy(ctx, plan.Repository.ValueString(), plan.Policy.ValueString()); err != nil {
		resp.Diagnostics.AddError("Failed to set the pull request creation policy", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *pullRequestCreationPolicyResource) Read(
	ctx context.Context,
	req resource.ReadRequest,
	resp *resource.ReadResponse,
) {
	var state pullRequestCreationPolicyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	repository, _, err := r.data.client.Repositories.Get(ctx, r.data.owner, state.Repository.ValueString())
	if isNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Failed to read the pull request creation policy", err.Error())
		return
	}
	if repository.PullRequestCreationPolicy == nil {
		resp.Diagnostics.AddError(
			"Failed to read the pull request creation policy",
			fmt.Sprintf("GitHub returned none for %s", state.Repository.ValueString()),
		)
		return
	}

	state.Policy = types.StringValue(*repository.PullRequestCreationPolicy)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *pullRequestCreationPolicyResource) Update(
	ctx context.Context,
	req resource.UpdateRequest,
	resp *resource.UpdateResponse,
) {
	var plan pullRequestCreationPolicyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.setPolicy(ctx, plan.Repository.ValueString(), plan.Policy.ValueString()); err != nil {
		resp.Diagnostics.AddError("Failed to set the pull request creation policy", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *pullRequestCreationPolicyResource) Delete(
	ctx context.Context,
	req resource.DeleteRequest,
	resp *resource.DeleteResponse,
) {
	var state pullRequestCreationPolicyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.setPolicy(ctx, state.Repository.ValueString(), policyAll)
	if err != nil && !isNotFound(err) {
		resp.Diagnostics.AddError("Failed to reset the pull request creation policy", err.Error())
	}
}

func (r *pullRequestCreationPolicyResource) ImportState(
	ctx context.Context,
	req resource.ImportStateRequest,
	resp *resource.ImportStateResponse,
) {
	resource.ImportStatePassthroughID(ctx, path.Root("repository"), req, resp)
}

func (r *pullRequestCreationPolicyResource) setPolicy(ctx context.Context, repository, policy string) error {
	updated, _, err := r.data.client.Repositories.Edit(ctx, r.data.owner, repository, &github.Repository{
		PullRequestCreationPolicy: &policy,
	})
	if err != nil {
		return err
	}

	if actual := updated.GetPullRequestCreationPolicy(); actual != policy {
		return fmt.Errorf("GitHub kept the policy of %s at %q", repository, actual)
	}

	return nil
}

func isNotFound(err error) bool {
	var responseErr *github.ErrorResponse
	return errors.As(err, &responseErr) && responseErr.Response.StatusCode == http.StatusNotFound
}
