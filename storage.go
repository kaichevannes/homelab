package main

import (
	"context"

	"github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes"
	yamlv2 "github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes/yaml/v2"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

func deployLocalPathProvisioner(ctx *pulumi.Context, k8sProvider *kubernetes.Provider) error {
	_, err := yamlv2.NewConfigFile(ctx, "local-path", &yamlv2.ConfigFileArgs{
		File: pulumi.String("https://raw.githubusercontent.com/rancher/local-path-provisioner/v0.0.39/deploy/local-path-storage.yaml"),
	},
		pulumi.Provider(k8sProvider),
		pulumi.Transforms([]pulumi.ResourceTransform{
			func(_ context.Context, args *pulumi.ResourceTransformArgs) *pulumi.ResourceTransformResult {
				switch args.Type {
				case "kubernetes:core/v1:ConfigMap":
					args.Props["data"].(pulumi.Map)["config.json"] = pulumi.String(`{"nodePathMap": [{"node":"DEFAULT_PATH_FOR_NON_LISTED_NODES","paths":["/var/local-path-provisioner"]}]}`)
				case "kubernetes:core/v1:Namespace":
					args.Props["metadata"] = pulumi.Map{
						"name":   pulumi.String("local-path-storage"),
						"labels": pulumi.Map{"pod-security.kubernetes.io/enforce": pulumi.String("privileged")},
					}
				default:
					return nil
				}
				return &pulumi.ResourceTransformResult{Props: args.Props, Opts: args.Opts}
			},
		}),
	)
	return err
}
