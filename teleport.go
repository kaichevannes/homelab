package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes"
	corev1 "github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes/core/v1"
	helmv4 "github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes/helm/v4"
	metav1 "github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes/meta/v1"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi/config"

	certmanagerv1 "homelab/sdks/certmanager/kubernetes/cert_manager/v1"
	cnpgv1 "homelab/sdks/cnpg/kubernetes/postgresql/v1"
	objectbucketv1alpha1 "homelab/sdks/rook/kubernetes/objectbucket/v1alpha1"

	"github.com/pulumi/pulumi-terraform-provider/sdks/go/teleport/v19/teleport"
)

func deployTeleport(ctx *pulumi.Context, k8sProvider *kubernetes.Provider, cnpg, certManager *helmv4.Chart) (*teleport.Provider, error) {
	ns, err := corev1.NewNamespace(ctx, "teleport", &corev1.NamespaceArgs{
		Metadata: &metav1.ObjectMetaArgs{
			Name: pulumi.String("teleport"),
		},
	}, pulumi.Provider(k8sProvider))
	if err != nil {
		return nil, err
	}

	selfSigned, err := certmanagerv1.NewIssuer(ctx, "teleport-selfsigned", &certmanagerv1.IssuerArgs{
		Metadata: &metav1.ObjectMetaArgs{
			Name:      pulumi.String("selfsigned"),
			Namespace: ns.Metadata.Name(),
		},
		Spec: &certmanagerv1.IssuerSpecArgs{
			SelfSigned: &certmanagerv1.IssuerSpecSelfSignedArgs{},
		},
	}, pulumi.Provider(k8sProvider), pulumi.DependsOn([]pulumi.Resource{certManager}))
	if err != nil {
		return nil, err
	}

	caCert, err := certmanagerv1.NewCertificate(ctx, "teleport-pg-ca", &certmanagerv1.CertificateArgs{
		Metadata: &metav1.ObjectMetaArgs{
			Name:      pulumi.String("teleport-pg-ca"),
			Namespace: ns.Metadata.Name(),
		},
		Spec: &certmanagerv1.CertificateSpecArgs{
			IsCA:       pulumi.Bool(true),
			CommonName: pulumi.String("teleport-pg-ca"),
			SecretName: pulumi.String("teleport-pg-ca"),
			Duration:   pulumi.String("87600h"),
			IssuerRef: &certmanagerv1.CertificateSpecIssuerRefArgs{
				Name: selfSigned.Metadata.Name().Elem(),
				Kind: pulumi.String("Issuer"),
			},
		},
	}, pulumi.Provider(k8sProvider))
	if err != nil {
		return nil, err
	}

	caIssuer, err := certmanagerv1.NewIssuer(ctx, "teleport-pg-ca-issuer", &certmanagerv1.IssuerArgs{
		Metadata: &metav1.ObjectMetaArgs{
			Name:      pulumi.String("pg-ca-issuer"),
			Namespace: ns.Metadata.Name(),
		},
		Spec: &certmanagerv1.IssuerSpecArgs{
			Ca: &certmanagerv1.IssuerSpecCaArgs{
				SecretName: caCert.Spec.SecretName(),
			},
		},
	}, pulumi.Provider(k8sProvider))
	if err != nil {
		return nil, err
	}

	serverCert, err := certmanagerv1.NewCertificate(ctx, "teleport-pg-server", &certmanagerv1.CertificateArgs{
		Metadata: &metav1.ObjectMetaArgs{
			Name:      pulumi.String("teleport-pg-server"),
			Namespace: ns.Metadata.Name(),
		},
		Spec: &certmanagerv1.CertificateSpecArgs{
			SecretName: pulumi.String("teleport-pg-server"),
			Usages:     pulumi.StringArray{pulumi.String("server auth")},
			DnsNames: pulumi.StringArray{
				pulumi.String("teleport-pg-rw"),
				pulumi.String("teleport-pg-rw.teleport"),
				pulumi.String("teleport-pg-rw.teleport.svc"),
				pulumi.String("teleport-pg-r"),
				pulumi.String("teleport-pg-ro"),
			},
			IssuerRef: &certmanagerv1.CertificateSpecIssuerRefArgs{
				Name: caIssuer.Metadata.Name().Elem(),
				Kind: pulumi.String("Issuer"),
			},
		},
	}, pulumi.Provider(k8sProvider))
	if err != nil {
		return nil, err
	}

	replicationCert, err := certmanagerv1.NewCertificate(ctx, "teleport-pg-replication", &certmanagerv1.CertificateArgs{
		Metadata: &metav1.ObjectMetaArgs{
			Name:      pulumi.String("teleport-pg-replication"),
			Namespace: ns.Metadata.Name(),
		},
		Spec: &certmanagerv1.CertificateSpecArgs{
			SecretName: pulumi.String("teleport-pg-replication"),
			Usages:     pulumi.StringArray{pulumi.String("client auth")},
			CommonName: pulumi.String("streaming_replica"),
			IssuerRef: &certmanagerv1.CertificateSpecIssuerRefArgs{
				Name: caIssuer.Metadata.Name().Elem(),
				Kind: pulumi.String("Issuer"),
			},
		},
	}, pulumi.Provider(k8sProvider))
	if err != nil {
		return nil, err
	}

	_, err = certmanagerv1.NewCertificate(ctx, "teleport-pg-client", &certmanagerv1.CertificateArgs{
		Metadata: &metav1.ObjectMetaArgs{
			Name:      pulumi.String("teleport-pg-client"),
			Namespace: ns.Metadata.Name(),
		},
		Spec: &certmanagerv1.CertificateSpecArgs{
			SecretName: pulumi.String("teleport-pg-client"),
			Usages:     pulumi.StringArray{pulumi.String("client auth")},
			CommonName: pulumi.String("teleport"),
			IssuerRef: &certmanagerv1.CertificateSpecIssuerRefArgs{
				Name: caIssuer.Metadata.Name().Elem(),
				Kind: pulumi.String("Issuer"),
			},
		},
	}, pulumi.Provider(k8sProvider))
	if err != nil {
		return nil, err
	}

	var nodes []Node
	config.New(ctx, "").RequireObject("nodes", &nodes)
	replicas := min(len(nodes), 3)
	pgCluster, err := cnpgv1.NewCluster(ctx, "teleport-pg", &cnpgv1.ClusterArgs{
		Metadata: &metav1.ObjectMetaArgs{
			Name:      pulumi.String("teleport-pg"),
			Namespace: ns.Metadata.Name(),
		},
		Spec: &cnpgv1.ClusterSpecArgs{
			ImageName: pulumi.String("ghcr.io/cloudnative-pg/postgresql:18-minimal-trixie"),
			Instances: pulumi.Int(replicas),
			Storage: &cnpgv1.ClusterSpecStorageArgs{
				Size:         pulumi.String("2Gi"),
				StorageClass: pulumi.String("local-path"),
			},
			WalStorage: &cnpgv1.ClusterSpecWalStorageArgs{
				Size:         pulumi.String("1Gi"),
				StorageClass: pulumi.String("local-path"),
			},
			Bootstrap: &cnpgv1.ClusterSpecBootstrapArgs{
				Initdb: &cnpgv1.ClusterSpecBootstrapInitdbArgs{
					Database: pulumi.String("teleport_backend"),
					Owner:    pulumi.String("teleport"),
				},
			},
			Certificates: &cnpgv1.ClusterSpecCertificatesArgs{
				ServerTLSSecret:      serverCert.Spec.SecretName(),
				ServerCASecret:       caCert.Spec.SecretName(),
				ClientCASecret:       caCert.Spec.SecretName(),
				ReplicationTLSSecret: replicationCert.Spec.SecretName(),
			},
			Postgresql: &cnpgv1.ClusterSpecPostgresqlArgs{
				Parameters: pulumi.StringMap{
					"wal_level":               pulumi.String("logical"),
					"output_plugin_libraries": pulumi.String("pgoutput, test_decoding, wal2json"),
				},
				Pg_hba: pulumi.StringArray{
					pulumi.String("hostssl all all all cert"),
				},
				Extensions: cnpgv1.ClusterSpecPostgresqlExtensionsArray{
					&cnpgv1.ClusterSpecPostgresqlExtensionsArgs{
						Name: pulumi.String("wal2json"),
						Image: &cnpgv1.ClusterSpecPostgresqlExtensionsImageArgs{
							Reference: pulumi.String("ghcr.io/cloudnative-pg/wal2json:2.6-18-trixie"),
						},
					},
				},
			},
			Managed: &cnpgv1.ClusterSpecManagedArgs{
				Roles: cnpgv1.ClusterSpecManagedRolesArray{
					&cnpgv1.ClusterSpecManagedRolesArgs{
						Name:        pulumi.String("teleport"),
						Login:       pulumi.Bool(true),
						Replication: pulumi.Bool(true),
					},
				},
			},
		},
	}, pulumi.Provider(k8sProvider), pulumi.DependsOn([]pulumi.Resource{cnpg}))
	if err != nil {
		return nil, err
	}

	auditDB, err := cnpgv1.NewDatabase(ctx, "teleport-audit", &cnpgv1.DatabaseArgs{
		Metadata: &metav1.ObjectMetaArgs{
			Name:      pulumi.String("teleport-audit"),
			Namespace: ns.Metadata.Name(),
		},
		Spec: &cnpgv1.DatabaseSpecArgs{
			Name:                  pulumi.String("teleport_audit"),
			Owner:                 pulumi.String("teleport"),
			DatabaseReclaimPolicy: pulumi.String("retain"),
			Cluster: &cnpgv1.DatabaseSpecClusterArgs{
				Name: pgCluster.Metadata.Name().Elem(),
			},
		},
	}, pulumi.Provider(k8sProvider))
	if err != nil {
		return nil, err
	}

	bucket, err := objectbucketv1alpha1.NewObjectBucketClaim(ctx, "teleport-recordings", &objectbucketv1alpha1.ObjectBucketClaimArgs{
		Metadata: &metav1.ObjectMetaArgs{
			Name:      pulumi.String("teleport-recordings"),
			Namespace: ns.Metadata.Name(),
		},
		Spec: &objectbucketv1alpha1.ObjectBucketClaimSpecArgs{
			BucketName:       pulumi.String("teleport-recordings"),
			StorageClassName: pulumi.String("ceph-bucket"),
		},
	}, pulumi.Provider(k8sProvider))
	if err != nil {
		return nil, err
	}

	botJSON, err := json.Marshal(map[string]any{
		"kind":    "bot",
		"version": "v1",
		"metadata": map[string]any{
			"name": "pulumi",
		},
		"spec": map[string]any{
			"roles": []string{"terraform-provider"},
		},
	})
	if err != nil {
		return nil, err
	}

	tokenJSON, err := json.Marshal(map[string]any{
		"kind":    "token",
		"version": "v2",
		"metadata": map[string]any{
			"name": "pulumi-esc",
		},
		"spec": map[string]any{
			"roles":       []string{"Bot"},
			"bot_name":    "pulumi",
			"join_method": "generic_oidc",
			"generic_oidc": map[string]any{
				"issuer":   "https://api.pulumi.com/oidc/v2",
				"audience": "teleport.kofu.sh",
				"allow_any": []map[string]any{
					{
						"conditions": []map[string]any{
							{
								"attribute": "sub",
								"eq": map[string]any{
									"value": "pulumi:org:459f3d42-0a5b-4574-b370-c80e6ff12e34:env:b0e2c8d1-751f-40d9-9fa8-31d65604579b",
								},
							},
						},
					},
				},
			},
		},
	})
	if err != nil {
		return nil, err
	}

	startupCM, err := corev1.NewConfigMap(ctx, "teleport-startup", &corev1.ConfigMapArgs{
		Metadata: &metav1.ObjectMetaArgs{
			Namespace: ns.Metadata.Name(),
		},
		Data: pulumi.StringMap{
			"resources.yaml": pulumi.String(string(botJSON) + "\n---\n" + string(tokenJSON)),
		},
	}, pulumi.Provider(k8sProvider))
	if err != nil {
		return nil, err
	}

	teleportCluster, err := helmv4.NewChart(ctx, "teleport", &helmv4.ChartArgs{
		Name:      pulumi.String("teleport"),
		Chart:     pulumi.String("teleport-cluster"),
		Version:   pulumi.String("19.0.3"),
		Namespace: ns.Metadata.Name(),
		RepositoryOpts: &helmv4.RepositoryOptsArgs{
			Repo: pulumi.String("https://charts.releases.teleport.dev"),
		},
		Values: pulumi.Map{
			"clusterName":       pulumi.String("teleport.kofu.sh"),
			"kubeClusterName":   pulumi.String("kofu"),
			"proxyListenerMode": pulumi.String("multiplex"),
			"service": pulumi.Map{
				"type": pulumi.String("ClusterIP"),
			},
			"ingress": pulumi.Map{
				"enabled":     pulumi.Bool(true),
				"useExisting": pulumi.Bool(true),
			},
			"persistence": pulumi.Map{
				"enabled": pulumi.Bool(false),
			},
			"highAvailability": pulumi.Map{
				"replicaCount": pulumi.Int(min(replicas, 2)),
			},
			"authentication": pulumi.Map{
				"type":          pulumi.String("github"),
				"connectorName": pulumi.String("github"),
				"localAuth":     pulumi.Bool(false),
			},
			"auth": pulumi.Map{
				"teleportConfig": pulumi.Map{
					"teleport": pulumi.Map{
						"storage": pulumi.Map{
							"type":        pulumi.String("postgresql"),
							"conn_string": pulumi.String("postgresql://teleport@teleport-pg-rw.teleport.svc:5432/teleport_backend?sslmode=verify-full&sslrootcert=/etc/pg-client/ca.crt&sslcert=/etc/pg-client/tls.crt&sslkey=/etc/pg-client/tls.key&pool_max_conns=20"),
							"audit_events_uri": pulumi.StringArray{
								pulumi.String("postgresql://teleport@teleport-pg-rw.teleport.svc:5432/teleport_audit?sslmode=verify-full&sslrootcert=/etc/pg-client/ca.crt&sslcert=/etc/pg-client/tls.crt&sslkey=/etc/pg-client/tls.key"),
							},
							"audit_sessions_uri": pulumi.String("s3://teleport-recordings?endpoint=http://rook-ceph-rgw-ceph-objectstore.rook-ceph.svc:80"),
						},
					},
				},
				"extraArgs": pulumi.ToStringArray([]string{"--apply-on-startup=/etc/teleport-startup/resources.yaml"}),
				"extraEnv": pulumi.Array{
					pulumi.Map{
						"name": pulumi.String("AWS_ACCESS_KEY_ID"),
						"valueFrom": pulumi.Map{
							"secretKeyRef": pulumi.Map{
								"name": pulumi.String("teleport-recordings"),
								"key":  pulumi.String("AWS_ACCESS_KEY_ID"),
							},
						},
					},
					pulumi.Map{
						"name": pulumi.String("AWS_SECRET_ACCESS_KEY"),
						"valueFrom": pulumi.Map{
							"secretKeyRef": pulumi.Map{
								"name": pulumi.String("teleport-recordings"),
								"key":  pulumi.String("AWS_SECRET_ACCESS_KEY"),
							},
						},
					},
				},
				"extraVolumes": pulumi.Array{
					pulumi.Map{
						"name": pulumi.String("pg-client"),
						"secret": pulumi.Map{
							"secretName":  pulumi.String("teleport-pg-client"),
							"defaultMode": pulumi.Int(0400),
						},
					},
					pulumi.Map{
						"name":      pulumi.String("startup"),
						"configMap": pulumi.Map{"name": startupCM.Metadata.Name()},
					},
				},
				"extraVolumeMounts": pulumi.Array{
					pulumi.Map{
						"name":      pulumi.String("pg-client"),
						"mountPath": pulumi.String("/etc/pg-client"),
						"readOnly":  pulumi.Bool(true),
					},
					pulumi.Map{
						"name":      pulumi.String("startup"),
						"mountPath": pulumi.String("/etc/teleport-startup"),
						"readOnly":  pulumi.Bool(true),
					},
				},
			},
			"proxy": pulumi.Map{
				"teleportConfig": pulumi.Map{
					"proxy_service": pulumi.Map{
						"proxy_protocol_allow_downgrade": pulumi.Bool(true),
					},
				},
			},
		},
	}, pulumi.Provider(k8sProvider), pulumi.DependsOn([]pulumi.Resource{pgCluster, auditDB, bucket}))

	tbotConfig, err := json.Marshal(map[string]any{
		"version":      "v2",
		"proxy_server": "teleport.kofu.sh:443",
		"oneshot":      true,
		"onboarding": map[string]any{
			"join_method": "generic_oidc",
			"token":       "pulumi-esc",
			"generic_oidc": map[string]any{
				"command": []string{"pulumi", "env", "open", "kofu/teleport/kofu", "teleport.oidcToken", "--format", "string"},
			},
		},
		"storage": map[string]any{
			"type": "memory",
		},
		"services": []map[string]any{
			{
				"type": "identity",
				"destination": map[string]any{
					"type": "directory",
					"path": ".tbot",
				},
			},
		},
	})
	if err != nil {
		return nil, err
	}

	identityPath := teleportCluster.Resources.ApplyT(func(_ []any) (string, error) {
		var out []byte
		var err error
		for range 30 {
			cmd := exec.Command("tbot", "start")
			cmd.Env = append(os.Environ(), "TBOT_CONFIG="+base64.StdEncoding.EncodeToString(tbotConfig))
			if out, err = cmd.CombinedOutput(); err == nil {
				return ".tbot/identity", nil
			}
			time.Sleep(10 * time.Second)
		}
		return "", fmt.Errorf("tbot: %w\n%s", err, out)
	}).(pulumi.StringOutput)

	return teleport.NewProvider(ctx, "teleport", &teleport.ProviderArgs{
		Addr:             pulumi.String("teleport.kofu.sh:443"),
		IdentityFilePath: identityPath,
	})
}
