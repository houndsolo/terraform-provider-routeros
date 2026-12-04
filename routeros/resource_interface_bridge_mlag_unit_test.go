package routeros

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

// This client records requests without opening a connection to any device.
type mlagRecordingClient struct {
	transport TransportType
	methods   []crudMethod
	paths     []string
	items     []MikrotikItem
}

func (c *mlagRecordingClient) GetExtraParams() *ExtraParams {
	return &ExtraParams{SuppressSysODelWarn: true}
}
func (c *mlagRecordingClient) GetTransport() TransportType { return c.transport }
func (c *mlagRecordingClient) SendRequest(method crudMethod, url *URL, item MikrotikItem, result interface{}) error {
	c.methods = append(c.methods, method)
	c.paths = append(c.paths, url.Path)
	c.items = append(c.items, item)
	if method == crudRead {
		if r, ok := result.(*MikrotikItem); ok {
			*r = MikrotikItem{"bridge": "bridge1", "peer-port": "ether2"}
			return nil
		}
	}
	return fmt.Errorf("recorded request")
}

func mlagUnitData(r *schema.Resource, configured map[string]interface{}, observed map[string]interface{}) *schema.ResourceData {
	values := map[string]cty.Value{}
	for k, s := range r.Schema {
		typ := cty.String
		switch s.Type {
		case schema.TypeBool:
			typ = cty.Bool
		case schema.TypeInt:
			typ = cty.Number
		case schema.TypeSet:
			typ = cty.Set(cty.String)
		}
		values[k] = cty.NullVal(typ)
	}
	for k, v := range configured {
		switch v := v.(type) {
		case string:
			values[k] = cty.StringVal(v)
		case bool:
			values[k] = cty.BoolVal(v)
		case int:
			values[k] = cty.NumberIntVal(int64(v))
		}
	}
	d := r.Data(&terraform.InstanceState{RawConfig: cty.ObjectVal(values)})
	for k, v := range observed {
		_ = d.Set(k, v)
	}
	for k, v := range configured {
		_ = d.Set(k, v)
	}
	return d
}

func TestBridgeMlagVersionGuards(t *testing.T) {
	original := RouterOSVersion
	t.Cleanup(func() { RouterOSVersion = original })
	tests := []struct {
		version, field string
		value          interface{}
		allowed        bool
	}{
		{"7.21.3", "mlag_peer_port", "ether2", false},
		{"7.21.3", "mlag_priority", 0, false},
		{"7.22", "mlag_peer_port", "ether2", true},
		{"7.22", "mlag_heartbeat", "none", true},
		{"7.24.1", "mlag_init_delay", "1m", false},
		{"7.24.1", "mlag_lacp_fallback", false, false},
		{"7.25", "mlag_init_delay", "1m", true},
		{"7.25.2", "mlag_lacp_fallback", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.version+"/"+tt.field, func(t *testing.T) {
			RouterOSVersion = tt.version
			for _, update := range []bool{false, true} {
				r := ResourceInterfaceBridge()
				d := mlagUnitData(r, map[string]interface{}{"name": "bridge1", tt.field: tt.value}, nil)
				c := &mlagRecordingClient{transport: TransportREST}
				var diags diag.Diagnostics
				if update {
					d.SetId("*1")
					diags = r.UpdateContext(context.Background(), d, c)
				} else {
					diags = r.CreateContext(context.Background(), d, c)
				}
				if tt.allowed {
					if len(c.paths) == 0 {
						t.Fatalf("supported config blocked: %v", diags)
					}
				} else if len(c.paths) != 0 || !diags.HasError() || !strings.Contains(diags[0].Summary, tt.field) {
					t.Fatalf("guard failed: requests=%v diagnostics=%v", c.paths, diags)
				}
			}
		})
	}
	// Ordinary bridges on older releases must omit unconfigured MLAG settings.
	RouterOSVersion = "7.21.3"
	r := ResourceInterfaceBridge()
	d := mlagUnitData(r, map[string]interface{}{"name": "bridge1"}, nil)
	c := &mlagRecordingClient{transport: TransportREST}
	r.CreateContext(context.Background(), d, c)
	if len(c.paths) == 0 {
		t.Fatal("ordinary bridge unexpectedly blocked")
	}
	for k := range c.items[0] {
		if strings.HasPrefix(k, "mlag-") {
			t.Fatalf("unconfigured field sent: %s", k)
		}
	}
}

func TestLegacyMlagLifecycle(t *testing.T) {
	original := RouterOSVersion
	t.Cleanup(func() { RouterOSVersion = original })
	for _, transport := range []TransportType{TransportAPI, TransportREST} {
		RouterOSVersion = "7.21.3"
		r := ResourceInterfaceBridgeMlag()
		for _, update := range []bool{false, true} {
			c := &mlagRecordingClient{transport: transport}
			d := mlagUnitData(r, map[string]interface{}{"bridge": "bridge1", "peer_port": "ether2"}, nil)
			if update {
				r.UpdateContext(context.Background(), d, c)
			} else {
				r.CreateContext(context.Background(), d, c)
			}
			want := "/interface/bridge/mlag"
			if transport == TransportREST {
				want += "/set"
			}
			if len(c.paths) != 1 || c.paths[0] != want || c.methods[0] != crudPost {
				t.Fatalf("legacy singleton write changed: %v %v", c.methods, c.paths)
			}
		}
	}
	for _, version := range []string{"7.22", "7.25.2"} {
		RouterOSVersion = version
		r := ResourceInterfaceBridgeMlag()
		d := mlagUnitData(r, map[string]interface{}{"bridge": "bridge1", "peer_port": "ether2"}, nil)
		d.SetId("interface.bridge.mlag")
		c := &mlagRecordingClient{}
		diags := r.ReadContext(context.Background(), d, c)
		if diags.HasError() || len(diags) != 1 || diags[0].Severity != diag.Warning || d.Id() == "" {
			t.Fatalf("migration refresh failed: %v", diags)
		}
		if !r.CreateContext(context.Background(), d, c).HasError() || !r.UpdateContext(context.Background(), d, c).HasError() {
			t.Fatal("legacy writes allowed on new RouterOS")
		}
		if diags := r.DeleteContext(context.Background(), d, c); diags.HasError() || d.Id() != "" {
			t.Fatalf("state removal failed: %v", diags)
		}
		if len(c.paths) != 0 {
			t.Fatalf("removed menu accessed: %v", c.paths)
		}
	}
	RouterOSVersion = "7.21.3"
	r := ResourceInterfaceBridgeMlag()
	d := mlagUnitData(r, nil, nil)
	c := &mlagRecordingClient{}
	if diags := r.ReadContext(context.Background(), d, c); diags.HasError() || d.Get("peer_port") != "ether2" {
		t.Fatalf("legacy refresh failed: %v", diags)
	}
}

func TestMlagSchemaSerialization(t *testing.T) {
	original := RouterOSVersion
	RouterOSVersion = "7.25.2"
	t.Cleanup(func() { RouterOSVersion = original })
	for _, tt := range []struct {
		r        *schema.Resource
		config   map[string]interface{}
		want     MikrotikItem
		readOnly MikrotikItem
	}{
		{ResourceInterfaceBridge(), map[string]interface{}{"mlag_peer_port": "bond1", "mlag_priority": 0, "mlag_heartbeat": "5s", "mlag_init_delay": "1m", "mlag_lacp_fallback": false, "dhcpv6_snooping": false, "ra_guard": false}, MikrotikItem{"mlag-peer-port": "bond1", "mlag-priority": "0", "mlag-heartbeat": "5s", "mlag-init-delay": "1m", "mlag-lacp-fallback": "no", "dhcpv6-snooping": "no", "ra-guard": "no"}, MikrotikItem{"managed": "true"}},
		{ResourceInterfaceBonding(), map[string]interface{}{"lacp_system_id": "02:00:00:00:00:01", "lacp_system_priority": 0, "mlag_id": 10}, MikrotikItem{"lacp-system-id": "02:00:00:00:00:01", "lacp-system-priority": "0", "mlag-id": "10"}, nil},
		{ResourceInterfaceBridgePort(), map[string]interface{}{"trusted_ra": false, "trusted_dhcpv6": false, "trusted_arp": false}, MikrotikItem{"trusted-ra": "no", "trusted-dhcpv6": "no", "trusted-arp": "no"}, MikrotikItem{"managed": "true", "actual-path-cost": "10"}},
	} {
		d := mlagUnitData(tt.r, tt.config, nil)
		item, _ := TerraformResourceDataToMikrotik(tt.r.Schema, d)
		for k, v := range tt.want {
			if item[k] != v {
				t.Fatalf("%s = %q, want %q", k, item[k], v)
			}
		}
		read := MikrotikItem{}
		for k, v := range tt.want {
			read[k] = v
		}
		for k, v := range tt.readOnly {
			read[k] = v
		}
		if diags := MikrotikResourceDataToTerraform(read, tt.r.Schema, d); len(diags) != 0 {
			t.Fatalf("new fields not decoded: %v", diags)
		}
	}
}

func TestMlagProviderSchema(t *testing.T) {
	if err := Provider().InternalValidate(); err != nil {
		t.Fatal(err)
	}
}
