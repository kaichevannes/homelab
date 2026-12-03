# Homelab

## Proxmox 

1. Set up opentofu API token

```bash
pveum user add opentofu@pve
pveum role add OpenTofu -privs "Datastore.Allocate Datastore.AllocateSpace Datastore.Audit Pool.Allocate SDN.Audit SDN.Use Sys.Audit VM.Allocate VM.Audit VM.Clone VM.Config.CDROM VM.Config.Cloudinit VM.Config.CPU VM.Config.Disk VM.Config.HWType VM.Config.Memory VM.Config.Network VM.Config.Options VM.GuestAgent.Audit VM.PowerMgmt"
pveum aclmod / -user opentofu@pve -role OpenTofu
pveum user token add opentofu@pve opentofu-token --privsep=0
```

2. Add `proxmox/terraform.tfvars` config file

```hcl
proxmox_api_token = "opentofu@pve!opentofu-token=XXXXX-XXXXX-XXXXX-XXXXX-XXXXX"
```
