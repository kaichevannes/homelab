package main

import (
	kubevirtv1 "homelab/sdks/kubevirt/kubernetes/kubevirt/v1"

	"github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes"
	corev1 "github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes/core/v1"
	metav1 "github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes/meta/v1"
	"github.com/pulumi/pulumi-terraform-provider/sdks/go/teleport/v19/teleport"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

func createRexVM(ctx *pulumi.Context, k8sProvider *kubernetes.Provider, teleportProvider *teleport.Provider, kubevirt pulumi.Resource) error {
	ns, err := corev1.NewNamespace(ctx, "rex", &corev1.NamespaceArgs{
		Metadata: &metav1.ObjectMetaArgs{
			Name: pulumi.String("rex"),
		},
	}, pulumi.Provider(k8sProvider))
	if err != nil {
		return err
	}

	sa, err := corev1.NewServiceAccount(ctx, "rex", &corev1.ServiceAccountArgs{
		Metadata: &metav1.ObjectMetaArgs{
			Name:      pulumi.String("rex"),
			Namespace: ns.Metadata.Name(),
		},
	}, pulumi.Provider(k8sProvider))
	if err != nil {
		return err
	}

	token, err := teleport.NewProvisionToken(ctx, "rex", &teleport.ProvisionTokenArgs{
		Version: pulumi.String("v2"),
		Metadata: &teleport.ProvisionTokenMetadataArgs{
			Name: pulumi.String("rex"),
		},
		Spec: &teleport.ProvisionTokenSpecArgs{
			Roles:      pulumi.StringArray{pulumi.String("Node")},
			JoinMethod: pulumi.String("kubernetes"),
			Kubernetes: &teleport.ProvisionTokenSpecKubernetesArgs{
				Type: pulumi.String("in_cluster"),
				Allows: teleport.ProvisionTokenSpecKubernetesAllowArray{
					&teleport.ProvisionTokenSpecKubernetesAllowArgs{
						ServiceAccount: pulumi.String("rex:rex"),
					},
				},
			},
		},
	}, pulumi.Provider(teleportProvider))
	if err != nil {
		return err
	}

	home, err := corev1.NewPersistentVolumeClaim(ctx, "rex-home", &corev1.PersistentVolumeClaimArgs{
		Metadata: &metav1.ObjectMetaArgs{
			Name:      pulumi.String("rex-home"),
			Namespace: ns.Metadata.Name(),
		},
		Spec: &corev1.PersistentVolumeClaimSpecArgs{
			AccessModes:      pulumi.StringArray{pulumi.String("ReadWriteOnce")},
			StorageClassName: pulumi.String("local-path"),
			Resources: &corev1.VolumeResourceRequirementsArgs{
				Requests: pulumi.StringMap{"storage": pulumi.String("100Gi")},
			},
		},
	}, pulumi.Provider(k8sProvider), pulumi.Protect(true))
	if err != nil {
		return err
	}

	virtio := &kubevirtv1.VirtualMachineSpecTemplateSpecDomainDevicesDisksDiskArgs{
		Bus: pulumi.String("virtio"),
	}

	_, err = kubevirtv1.NewVirtualMachine(ctx, "rex", &kubevirtv1.VirtualMachineArgs{
		Metadata: &metav1.ObjectMetaArgs{
			Name:      pulumi.String("rex"),
			Namespace: ns.Metadata.Name(),
		},
		Spec: &kubevirtv1.VirtualMachineSpecArgs{
			RunStrategy: pulumi.String("Always"),
			Template: &kubevirtv1.VirtualMachineSpecTemplateArgs{
				Spec: &kubevirtv1.VirtualMachineSpecTemplateSpecArgs{
					Domain: &kubevirtv1.VirtualMachineSpecTemplateSpecDomainArgs{
						Cpu: &kubevirtv1.VirtualMachineSpecTemplateSpecDomainCpuArgs{
							Cores: pulumi.Int(6),
						},
						Memory: &kubevirtv1.VirtualMachineSpecTemplateSpecDomainMemoryArgs{
							Guest: pulumi.String("4Gi"),
						},
						Devices: &kubevirtv1.VirtualMachineSpecTemplateSpecDomainDevicesArgs{
							Disks: kubevirtv1.VirtualMachineSpecTemplateSpecDomainDevicesDisksArray{
								&kubevirtv1.VirtualMachineSpecTemplateSpecDomainDevicesDisksArgs{
									Name: pulumi.String("root"),
									Disk: virtio,
								},
								&kubevirtv1.VirtualMachineSpecTemplateSpecDomainDevicesDisksArgs{
									Name:   pulumi.String("home"),
									Serial: pulumi.String("rex-home"),
									Disk:   virtio,
								},
								&kubevirtv1.VirtualMachineSpecTemplateSpecDomainDevicesDisksArgs{
									Name:   pulumi.String("serviceaccount"),
									Serial: pulumi.String("rex-sa"),
									Disk:   virtio,
								},
							},
							Interfaces: kubevirtv1.VirtualMachineSpecTemplateSpecDomainDevicesInterfacesArray{
								&kubevirtv1.VirtualMachineSpecTemplateSpecDomainDevicesInterfacesArgs{
									Name:       pulumi.String("default"),
									Masquerade: pulumi.StringMap{},
								},
							},
						},
					},
					Networks: kubevirtv1.VirtualMachineSpecTemplateSpecNetworksArray{
						&kubevirtv1.VirtualMachineSpecTemplateSpecNetworksArgs{
							Name: pulumi.String("default"),
							Pod:  &kubevirtv1.VirtualMachineSpecTemplateSpecNetworksPodArgs{},
						},
					},
					Volumes: kubevirtv1.VirtualMachineSpecTemplateSpecVolumesArray{
						&kubevirtv1.VirtualMachineSpecTemplateSpecVolumesArgs{
							Name: pulumi.String("root"),
							ContainerDisk: &kubevirtv1.VirtualMachineSpecTemplateSpecVolumesContainerDiskArgs{
								Image: pulumi.String("ghcr.io/kaichevannes/rex:0.1.0"),
							},
						},
						&kubevirtv1.VirtualMachineSpecTemplateSpecVolumesArgs{
							Name: pulumi.String("home"),
							PersistentVolumeClaim: &kubevirtv1.VirtualMachineSpecTemplateSpecVolumesPersistentVolumeClaimArgs{
								ClaimName: home.Metadata.Name().Elem(),
							},
						},
						&kubevirtv1.VirtualMachineSpecTemplateSpecVolumesArgs{
							Name: pulumi.String("serviceaccount"),
							ServiceAccount: &kubevirtv1.VirtualMachineSpecTemplateSpecVolumesServiceAccountArgs{
								ServiceAccountName: sa.Metadata.Name(),
							},
						},
					},
				},
			},
		},
	}, pulumi.Provider(k8sProvider), pulumi.DependsOn([]pulumi.Resource{kubevirt, token}))
	return err
}
