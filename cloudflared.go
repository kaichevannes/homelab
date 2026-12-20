package main

import (
	"github.com/pulumi/pulumi-cloudflare/sdk/v6/go/cloudflare"
	"github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes"
	corev1 "github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes/core/v1"
	helmv4 "github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes/helm/v4"
	metav1 "github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes/meta/v1"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

func deployCloudflared(ctx *pulumi.Context, k8sProvider *kubernetes.Provider, tunnel *cloudflare.ZeroTrustTunnelCloudflared) error {
	token := cloudflare.GetZeroTrustTunnelCloudflaredTokenOutput(ctx, cloudflare.GetZeroTrustTunnelCloudflaredTokenOutputArgs{
		AccountId: tunnel.AccountId,
		TunnelId:  tunnel.ID(),
	})

	ns, err := corev1.NewNamespace(ctx, "cloudflared", &corev1.NamespaceArgs{
		Metadata: &metav1.ObjectMetaArgs{Name: pulumi.String("cloudflared")},
	}, pulumi.Provider(k8sProvider))
	if err != nil {
		return err
	}

	_, err = helmv4.NewChart(ctx, "cloudflared", &helmv4.ChartArgs{
		Chart:     pulumi.String("cloudflare-tunnel-remote"),
		Version:   pulumi.String("0.1.2"),
		Namespace: ns.Metadata.Name(),
		RepositoryOpts: &helmv4.RepositoryOptsArgs{
			Repo: pulumi.String("https://cloudflare.github.io/helm-charts"),
		},
		Values: pulumi.Map{
			"cloudflare": pulumi.Map{
				"tunnel_token": pulumi.ToSecret(token.Token()),
			},
			"image": pulumi.Map{
				"tag": pulumi.String("2026.12.2"),
			},
		},
	}, pulumi.Provider(k8sProvider))
	return err
}
