package main

import (
	"context"

	"github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes"
	corev1 "github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes/core/v1"
	helmv4 "github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes/helm/v4"
	metav1 "github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes/meta/v1"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi/config"
)

func deployCeph(ctx *pulumi.Context, k8sProvider *kubernetes.Provider) error {
	ns, err := corev1.NewNamespace(ctx, "rook-ceph", &corev1.NamespaceArgs{
		Metadata: &metav1.ObjectMetaArgs{
			Name:   pulumi.String("rook-ceph"),
			Labels: pulumi.StringMap{"pod-security.kubernetes.io/enforce": pulumi.String("privileged")},
		},
	}, pulumi.Provider(k8sProvider))
	if err != nil {
		return err
	}

	operator, err := helmv4.NewChart(ctx, "rook-ceph", &helmv4.ChartArgs{
		Chart:     pulumi.String("rook-ceph"),
		Version:   pulumi.String("1.21.5"),
		Namespace: ns.Metadata.Name(),
		RepositoryOpts: &helmv4.RepositoryOptsArgs{
			Repo: pulumi.String("https://charts.rook.io/release"),
		},
	}, pulumi.Provider(k8sProvider))
	if err != nil {
		return err
	}

	var nodes []Node
	config.New(ctx, "").RequireObject("nodes", &nodes)
	replicas := min(len(nodes), 3)

	_, err = helmv4.NewChart(ctx, "rook-ceph-cluster", &helmv4.ChartArgs{
		Chart:     pulumi.String("rook-ceph-cluster"),
		Version:   pulumi.String("1.21.5"),
		Namespace: ns.Metadata.Name(),
		RepositoryOpts: &helmv4.RepositoryOptsArgs{
			Repo: pulumi.String("https://charts.rook.io/release"),
		},
		Values: pulumi.Map{
			"toolbox": pulumi.Map{
				"enabled": pulumi.Bool(true),
			},
			"cephClusterSpec": pulumi.Map{
				"mon": pulumi.Map{
					"count": pulumi.Int(replicas),
				},
				"mgr": pulumi.Map{
					"count": pulumi.Int(min(len(nodes), 2)),
				},
				"resources": pulumi.Map{
					"mon": pulumi.Map{
						"requests": pulumi.Map{
							"memory": pulumi.String("512Mi"),
						},
						"limits": pulumi.Map{
							"memory": pulumi.String("1Gi"),
						},
					},
					"mgr": pulumi.Map{
						"requests": pulumi.Map{
							"memory": pulumi.String("256Mi"),
						},
						"limits": pulumi.Map{
							"memory": pulumi.String("1Gi"),
						},
					},
					"osd": pulumi.Map{
						"requests": pulumi.Map{
							"memory": pulumi.String("1Gi"),
						},
						"limits": pulumi.Map{
							"memory": pulumi.String("2Gi"),
						},
					},
				},
			},
			"cephFileSystems": pulumi.Array{},
		},
	},
		pulumi.Provider(k8sProvider),
		pulumi.DependsOn([]pulumi.Resource{operator}),
		pulumi.Transforms([]pulumi.ResourceTransform{
			func(_ context.Context, args *pulumi.ResourceTransformArgs) *pulumi.ResourceTransformResult {
				spec, ok := args.Props["spec"].(pulumi.Map)
				if !ok {
					return nil
				}
				replicated := pulumi.Map{
					"size":                   pulumi.Int(replicas),
					"requireSafeReplicaSize": pulumi.Bool(replicas >= 3),
				}
				switch args.Type {
				case "kubernetes:ceph.rook.io/v1:CephBlockPool":
					spec["replicated"] = replicated
				case "kubernetes:ceph.rook.io/v1:CephObjectStore":
					spec["metadataPool"] = pulumi.Map{
						"replicated": replicated,
					}
					spec["dataPool"] = pulumi.Map{
						"replicated": replicated,
					}
				default:
					return nil
				}
				return &pulumi.ResourceTransformResult{Props: args.Props, Opts: args.Opts}
			},
		}))

	return err
}
