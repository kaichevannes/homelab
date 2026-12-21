package main

import (
	"github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes"
	corev1 "github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes/core/v1"
	helmv4 "github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes/helm/v4"
	metav1 "github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes/meta/v1"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

func deployCertManager(ctx *pulumi.Context, k8sProvider *kubernetes.Provider) (*helmv4.Chart, error) {
	ns, err := corev1.NewNamespace(ctx, "cert-manager", &corev1.NamespaceArgs{
		Metadata: &metav1.ObjectMetaArgs{
			Name: pulumi.String("cert-manager"),
		},
	}, pulumi.Provider(k8sProvider))
	if err != nil {
		return nil, err
	}

	return helmv4.NewChart(ctx, "cert-manager", &helmv4.ChartArgs{
		Chart:     pulumi.String("cert-manager"),
		Version:   pulumi.String("v1.22.0"),
		Namespace: ns.Metadata.Name(),
		RepositoryOpts: &helmv4.RepositoryOptsArgs{
			Repo: pulumi.String("https://charts.jetstack.io"),
		},
		Values: pulumi.Map{
			"crds": pulumi.Map{
				"enabled": pulumi.Bool(true),
			},
		},
	}, pulumi.Provider(k8sProvider))
}
