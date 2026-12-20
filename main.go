package main

import "github.com/pulumi/pulumi/sdk/v3/go/pulumi"

func main() {
	pulumi.Run(func(ctx *pulumi.Context) error {
		kubeconfig, err := createTalosCluster(ctx)
		if err != nil {
			return err
		}

		tunnel, err := createCloudflareTunnel(ctx)
		if err != nil {
			return err
		}

		return deployCloudflared(ctx, kubeconfig, tunnel)
	})
}
