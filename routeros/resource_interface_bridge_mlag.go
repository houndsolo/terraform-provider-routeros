package routeros

import (
	"context"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

/*
{
	"bridge":"bridge1",
	"peer-port":"stack-link"
}
*/

// https://help.mikrotik.com/docs/display/ROS/Multi-chassis+Link+Aggregation+Group
func ResourceInterfaceBridgeMlag() *schema.Resource {
	resSchema := map[string]*schema.Schema{
		MetaResourcePath: PropResourcePath("/interface/bridge/mlag"),
		MetaId:           PropId(Id),

		"bridge": {
			Type:        schema.TypeString,
			Required:    true,
			Description: "The bridge interface where MLAG is being created.",
		},
		"heartbeat": {
			Type:     schema.TypeString,
			Optional: true,
			Description: "This setting controls how often heartbeat messages are sent to check the connection between peers. " +
				"If no heartbeat message is received for three intervals in a row, the peer logs a warning about " +
				"potential communication problems. If set to none, heartbeat messages are not sent at all.",
			DiffSuppressFunc: TimeEqual,
		},
		"peer_port": {
			Type:     schema.TypeString,
			Required: true,
			Description: "An interface that will be used as a peer port. Both peer devices are using inter-chassis " +
				"communication over these peer ports to establish MLAG and update the host table. Peer port should be " +
				"isolated on a different untagged VLAN using a pvid setting. Peer port can be configured as a bonding " +
				"interface.",
		},
		"priority": {
			Type:     schema.TypeInt,
			Optional: true,
			Description: "This setting changes the priority for selecting the primary MLAG node. A lower number means " +
				"higher priority. If both MLAG nodes have the same priority, the one with the lowest bridge MAC address " +
				"will become the primary device.",
			DiffSuppressFunc: AlwaysPresentNotUserProvided,
		},
	}

	validateLegacyMlag := func(*schema.ResourceData) diag.Diagnostics {
		atLeast722, err := routerOSVersionAtLeast("7.22")
		if err != nil {
			return diag.FromErr(err)
		}

		if atLeast722 {
			return diag.Errorf("routeros_bridge_mlag is only supported before RouterOS 7.22; manage MLAG with routeros_interface_bridge mlag_* attributes on RouterOS 7.22 and newer")
		}

		return nil
	}

	readLegacyMlag := func(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
		atLeast722, err := routerOSVersionAtLeast("7.22")
		if err != nil {
			return diag.FromErr(err)
		}

		if atLeast722 {
			return diag.Diagnostics{{
				Severity: diag.Warning,
				Summary:  "routeros_bridge_mlag is legacy on RouterOS 7.22 and newer",
				Detail:   "Configure mlag_* attributes on routeros_interface_bridge, import the existing bridge if needed, and remove routeros_bridge_mlag from configuration and state. Refresh preserves the legacy state without querying the removed menu.",
			}}
		}

		return DefaultSystemRead(resSchema)(ctx, d, m)
	}

	return &schema.Resource{
		Description: "Legacy MLAG resource for RouterOS versions before 7.22. " +
			"Use the `mlag_heartbeat`, `mlag_peer_port`, and `mlag_priority` attributes on `routeros_interface_bridge` for RouterOS 7.22 and newer. " +
			"RouterOS 7.25 adds `mlag_init_delay` and `mlag_lacp_fallback`.\n\n" +
			"To migrate, configure the bridge attributes and import the existing bridge if it is not already managed " +
			"(`terraform import routeros_interface_bridge.bridge '*1'`, replacing `*1` with the bridge ID). " +
			"Remove the legacy resource block and use `terraform state rm routeros_bridge_mlag.mlag` to forget its state. " +
			"Do not use a moved block: the legacy singleton and the bridge have different state shapes. " +
			"On RouterOS 7.22+, legacy refresh preserves state and emits a migration warning without querying the removed menu.",
		CreateContext: func(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
			if diags := validateLegacyMlag(d); diags.HasError() {
				return diags
			}
			return DefaultSystemCreate(resSchema)(ctx, d, m)
		},
		ReadContext: readLegacyMlag,
		UpdateContext: func(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
			if diags := validateLegacyMlag(d); diags.HasError() {
				return diags
			}
			return DefaultSystemUpdate(resSchema)(ctx, d, m)
		},
		DeleteContext: DefaultSystemDelete(resSchema),

		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},

		Schema: resSchema,
	}
}
