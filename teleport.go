package main

import (
	"github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes"
	corev1 "github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes/core/v1"
	helmv4 "github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes/helm/v4"
	metav1 "github.com/pulumi/pulumi-kubernetes/sdk/v4/go/kubernetes/meta/v1"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi/config"

	certmanagerv1 "homelab/sdks/certmanager/kubernetes/cert_manager/v1"
	cnpgv1 "homelab/sdks/cnpg/kubernetes/postgresql/v1"
	objectbucketv1alpha1 "homelab/sdks/rook/kubernetes/objectbucket/v1alpha1"
)

func deployTeleport(ctx *pulumi.Context, k8sProvider *kubernetes.Provider, cnpg, certManager *helmv4.Chart) error {
	ns, err := corev1.NewNamespace(ctx, "teleport", &corev1.NamespaceArgs{
		Metadata: &metav1.ObjectMetaArgs{
			Name: pulumi.String("teleport"),
		},
	}, pulumi.Provider(k8sProvider))
	if err != nil {
		return err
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
		return err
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
		return err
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
		return err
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
		return err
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
		return err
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
		return err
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
		return err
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
		return err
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
		return err
	}

	_, err = helmv4.NewChart(ctx, "teleport", &helmv4.ChartArgs{
		Name:      pulumi.String("teleport"),
		Chart:     pulumi.String("teleport-cluster"),
		Version:   pulumi.String("19.0.3"),
		Namespace: ns.Metadata.Name(),
		RepositoryOpts: &helmv4.RepositoryOptsArgs{
			Repo: pulumi.String("https://charts.releases.teleport.dev"),
		},
		Values: pulumi.Map{
			"clusterName":       pulumi.String("teleport.kofu.sh"),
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
				},
				"extraVolumeMounts": pulumi.Array{
					pulumi.Map{
						"name":      pulumi.String("pg-client"),
						"mountPath": pulumi.String("/etc/pg-client"),
						"readOnly":  pulumi.Bool(true),
					},
				},
			},
		},
	}, pulumi.Provider(k8sProvider), pulumi.DependsOn([]pulumi.Resource{pgCluster, auditDB, bucket}))
	return err
}
