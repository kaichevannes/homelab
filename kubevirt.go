package main

import (
	"github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes"
	metav1 "github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes/meta/v1"
	yamlv2 "github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes/yaml/v2"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"

	kubevirtv1 "homelab/sdks/kubevirt/kubernetes/kubevirt/v1"
)

func deployKubeVirt(ctx *pulumi.Context, k8sProvider *kubernetes.Provider) (pulumi.Resource, error) {
	operator, err := yamlv2.NewConfigFile(ctx, "kubevirt-operator", &yamlv2.ConfigFileArgs{
		File: pulumi.String("https://github.com/kubevirt/kubevirt/releases/download/v1.10.0/kubevirt-operator.yaml"),
	}, pulumi.Provider(k8sProvider))
	if err != nil {
		return nil, err
	}

	return kubevirtv1.NewKubeVirt(ctx, "kubevirt", &kubevirtv1.KubeVirtArgs{
		Metadata: &metav1.ObjectMetaArgs{
			Name:      pulumi.String("kubevirt"),
			Namespace: pulumi.String("kubevirt"),
			Annotations: pulumi.StringMap{
				"pulumi.com/waitFor": pulumi.String("condition=Available"),
			},
		},
		Spec: &kubevirtv1.KubeVirtSpecArgs{},
	}, pulumi.Provider(k8sProvider), pulumi.DependsOn([]pulumi.Resource{operator}))
}
