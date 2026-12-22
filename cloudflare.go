package main

import (
	"github.com/pulumi/pulumi-cloudflare/sdk/v6/go/cloudflare"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

func createCloudflareTunnel(ctx *pulumi.Context) (*cloudflare.ZeroTrustTunnelCloudflared, error) {
	zone, err := cloudflare.LookupZone(ctx, &cloudflare.LookupZoneArgs{
		Filter: &cloudflare.GetZoneFilter{
			Name:  pulumi.StringRef("kofu.sh"),
			Match: "all",
		},
	})
	if err != nil {
		return nil, err
	}

	zoneID := zone.Id
	accountID := zone.Account.Id

	tunnel, err := cloudflare.NewZeroTrustTunnelCloudflared(ctx, "homelab", &cloudflare.ZeroTrustTunnelCloudflaredArgs{
		AccountId: pulumi.String(accountID),
		Name:      pulumi.String("homelab"),
		ConfigSrc: pulumi.String("cloudflare"),
	})
	if err != nil {
		return nil, err
	}

	_, err = cloudflare.NewZeroTrustTunnelCloudflaredConfig(ctx, "homelab", &cloudflare.ZeroTrustTunnelCloudflaredConfigArgs{
		AccountId: pulumi.String(accountID),
		TunnelId:  tunnel.ID(),
		Config: &cloudflare.ZeroTrustTunnelCloudflaredConfigConfigArgs{
			Ingresses: cloudflare.ZeroTrustTunnelCloudflaredConfigConfigIngressArray{
				&cloudflare.ZeroTrustTunnelCloudflaredConfigConfigIngressArgs{
					Hostname: pulumi.String("teleport.kofu.sh"),
					Service:  pulumi.String("https://teleport.teleport.svc.cluster.local:443"),
					OriginRequest: &cloudflare.ZeroTrustTunnelCloudflaredConfigConfigIngressOriginRequestArgs{
						NoTlsVerify: pulumi.Bool(true),
					},
				},
				&cloudflare.ZeroTrustTunnelCloudflaredConfigConfigIngressArgs{
					Service: pulumi.String("http_status:404"),
				},
			},
		},
	})
	if err != nil {
		return nil, err
	}

	_, err = cloudflare.NewDnsRecord(ctx, "teleport", &cloudflare.DnsRecordArgs{
		ZoneId:  pulumi.String(zoneID),
		Name:    pulumi.String("teleport.kofu.sh"),
		Type:    pulumi.String("CNAME"),
		Content: pulumi.Sprintf("%s.cfargotunnel.com", tunnel.ID()),
		Proxied: pulumi.Bool(true),
		Ttl:     pulumi.Float64(1),
	})
	if err != nil {
		return nil, err
	}

	return tunnel, nil
}
