package main

import (
	"github.com/pulumi/pulumi-terraform-provider/sdks/go/teleport/v19/teleport"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi/config"
)

func createTeleportResources(ctx *pulumi.Context, teleportProvider *teleport.Provider) error {
	cfg := config.New(ctx, "")

	_, err := teleport.NewGithubConnector(ctx, "github", &teleport.GithubConnectorArgs{
		Version: pulumi.String("v3"),
		Metadata: &teleport.GithubConnectorMetadataArgs{
			Name: pulumi.String("github"),
		},
		Spec: &teleport.GithubConnectorSpecArgs{
			ClientId:     pulumi.String(cfg.Require("githubClientId")),
			ClientSecret: cfg.RequireSecret("githubClientSecret"),
			RedirectUrl:  pulumi.String("https://teleport.kofu.sh/v1/webapi/github/callback"),
			Display:      pulumi.String("GitHub"),
			TeamsToRoles: teleport.GithubConnectorSpecTeamsToRoleArray{
				&teleport.GithubConnectorSpecTeamsToRoleArgs{
					Organization: pulumi.String(cfg.Require("githubOrganization")),
					Team:         pulumi.String("admins"),
					Roles: pulumi.StringArray{
						pulumi.String("access"),
						pulumi.String("editor"),
					},
				},
			},
		},
	}, pulumi.Provider(teleportProvider))
	return err
}
