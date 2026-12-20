package main

import (
	"encoding/json"

	"github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi/config"
	"github.com/pulumiverse/pulumi-talos/sdk/go/talos/client"
	"github.com/pulumiverse/pulumi-talos/sdk/go/talos/cluster"
	"github.com/pulumiverse/pulumi-talos/sdk/go/talos/machine"
)

type Node struct {
	Name string `json:"name"`
	MAC  string `json:"mac"`
	IP   string `json:"ip"`
}

func createTalosCluster(ctx *pulumi.Context) (*kubernetes.Provider, error) {
	cfg := config.New(ctx, "")
	clusterName := cfg.Require("clusterName")
	clusterVIP := cfg.Require("clusterVip")
	clusterEndpoint := "https://" + clusterVIP + ":6443"
	gateway := cfg.Require("gateway")

	var nodes []Node
	cfg.RequireObject("nodes", &nodes)

	secrets, err := machine.NewSecrets(ctx, "secrets", nil)
	if err != nil {
		return nil, err
	}

	var applies []pulumi.Resource
	for _, node := range nodes {
		clusterPatch, err := json.Marshal(map[string]any{
			"machine": map[string]any{
				"install": map[string]any{
					"disk": "/dev/nvme0n1",
				},
				"kubelet": map[string]any{
					"extraMounts": []map[string]any{{
						"destination": "/var/local-path-provisioner",
						"type":        "bind",
						"source":      "/var/local-path-provisioner",
						"options":     []string{"bind", "rshared", "rw"},
					}},
				},
			},
			"cluster": map[string]any{
				"allowSchedulingOnControlPlanes": true,
			},
		})
		if err != nil {
			return nil, err
		}

		hostnamePatch, err := json.Marshal(map[string]any{
			"apiVersion": "v1alpha1",
			"kind":       "HostnameConfig",
			"auto":       "off",
			"hostname":   node.Name,
		})
		if err != nil {
			return nil, err
		}

		networkPatch, err := json.Marshal(map[string]any{
			"machine": map[string]any{
				"network": map[string]any{
					"interfaces": []any{
						map[string]any{
							"deviceSelector": map[string]any{"hardwareAddr": node.MAC},
							"addresses":      []string{node.IP + "/24"},
							"routes": []any{
								map[string]any{"network": "0.0.0.0/0", "gateway": gateway},
							},
							"vip": map[string]any{"ip": clusterVIP},
						},
					},
				},
			},
		})
		if err != nil {
			return nil, err
		}

		apply, err := machine.NewConfigurationApply(ctx, "apply-"+node.Name, &machine.ConfigurationApplyArgs{
			Node:                pulumi.String(node.IP),
			ClientConfiguration: secrets.ClientConfiguration,
			MachineConfigurationInput: machine.GetConfigurationOutput(ctx, machine.GetConfigurationOutputArgs{
				ClusterName:     pulumi.String(clusterName),
				ClusterEndpoint: pulumi.String(clusterEndpoint),
				MachineType:     pulumi.String("controlplane"),
				MachineSecrets:  secrets.MachineSecrets,
			}).MachineConfiguration(),
			ConfigPatches: pulumi.StringArray{
				pulumi.String(string(clusterPatch)),
				pulumi.String(string(hostnamePatch)),
				pulumi.String(string(networkPatch)),
			},
		})
		if err != nil {
			return nil, err
		}
		applies = append(applies, apply)
	}

	bootstrap, err := machine.NewBootstrap(ctx, "bootstrap", &machine.BootstrapArgs{
		Node:                pulumi.String(nodes[0].IP),
		ClientConfiguration: secrets.ClientConfiguration,
	}, pulumi.DependsOn(applies))
	if err != nil {
		return nil, err
	}

	kubeconfig, err := cluster.NewKubeconfig(ctx, "kubeconfig", &cluster.KubeconfigArgs{
		Node: pulumi.String(nodes[0].IP),
		ClientConfiguration: cluster.KubeconfigClientConfigurationArgs{
			CaCertificate:     secrets.ClientConfiguration.CaCertificate(),
			ClientCertificate: secrets.ClientConfiguration.ClientCertificate(),
			ClientKey:         secrets.ClientConfiguration.ClientKey(),
		},
	}, pulumi.DependsOn([]pulumi.Resource{bootstrap}))
	if err != nil {
		return nil, err
	}

	var nodeIPs pulumi.StringArray
	for _, node := range nodes {
		nodeIPs = append(nodeIPs, pulumi.String(node.IP))
	}
	talosconfig := client.GetConfigurationOutput(ctx, client.GetConfigurationOutputArgs{
		ClusterName: pulumi.String(clusterName),
		ClientConfiguration: client.GetConfigurationClientConfigurationArgs{
			CaCertificate:     secrets.ClientConfiguration.CaCertificate(),
			ClientCertificate: secrets.ClientConfiguration.ClientCertificate(),
			ClientKey:         secrets.ClientConfiguration.ClientKey(),
		},
		Endpoints: nodeIPs,
	})

	ctx.Export("kubeconfig", pulumi.ToSecret(kubeconfig.KubeconfigRaw))
	ctx.Export("talosconfig", pulumi.ToSecret(talosconfig.TalosConfig()))

	return kubernetes.NewProvider(ctx, "talos", &kubernetes.ProviderArgs{
		Kubeconfig: kubeconfig.KubeconfigRaw,
	})
}
