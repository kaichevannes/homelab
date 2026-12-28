package main

import "github.com/pulumi/pulumi/sdk/v3/go/pulumi"

func main() {
	pulumi.Run(func(ctx *pulumi.Context) error {
		k8sProvider, err := createTalosCluster(ctx)
		if err != nil {
			return err
		}

		tunnel, err := createCloudflareTunnel(ctx)
		if err != nil {
			return err
		}

		if err := deployLocalPathProvisioner(ctx, k8sProvider); err != nil {
			return err
		}

		if err := deployCeph(ctx, k8sProvider); err != nil {
			return err
		}

		certManager, err := deployCertManager(ctx, k8sProvider)
		if err != nil {
			return err
		}

		cnpg, err := deployCNPG(ctx, k8sProvider)
		if err != nil {
			return err
		}

		if err := deployCloudflared(ctx, k8sProvider, tunnel); err != nil {
			return err
		}

		teleportProvider, err := deployTeleport(ctx, k8sProvider, cnpg, certManager)
		if err != nil {
			return err
		}

		if err := createTeleportResources(ctx, teleportProvider); err != nil {
			return err
		}

		kubevirt, err := deployKubeVirt(ctx, k8sProvider)
		if err != nil {
			return err
		}

		if err := createRexVM(ctx, k8sProvider, teleportProvider, kubevirt); err != nil {
			return err
		}

		return nil
	})
}
