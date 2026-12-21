package main

import (
	"github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes"
	corev1 "github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes/core/v1"
	helmv4 "github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes/helm/v4"
	metav1 "github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes/meta/v1"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

func deployCNPG(ctx *pulumi.Context, k8sProvider *kubernetes.Provider) (*helmv4.Chart, error) {
	ns, err := corev1.NewNamespace(ctx, "cnpg-system", &corev1.NamespaceArgs{
		Metadata: &metav1.ObjectMetaArgs{Name: pulumi.String("cnpg-system")},
	}, pulumi.Provider(k8sProvider))
	if err != nil {
		return nil, err
	}

	return helmv4.NewChart(ctx, "cloudnative-pg", &helmv4.ChartArgs{
		Chart:     pulumi.String("cloudnative-pg"),
		Version:   pulumi.String("0.30.0"),
		Namespace: ns.Metadata.Name(),
		RepositoryOpts: &helmv4.RepositoryOptsArgs{
			Repo: pulumi.String("https://cloudnative-pg.github.io/charts"),
		},
	}, pulumi.Provider(k8sProvider))
}
