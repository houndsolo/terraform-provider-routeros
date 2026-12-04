resource "routeros_interface_bridge" "bridge" {
  name           = "bridge"
  vlan_filtering = true
}

# RouterOS 7.22+ MLAG example. The peer port must already exist and be
# added to the bridge, with matching VLAN membership on both peers.
resource "routeros_interface_bridge" "mlag_bridge" {
  name           = "bridge1"
  vlan_filtering = true
  mlag_peer_port = "stack-link"
  mlag_heartbeat = "5s"
  mlag_priority  = 100
}

# Additional controls available in RouterOS 7.25+.
resource "routeros_interface_bridge" "mlag_bridge_725" {
  name               = "bridge-mlag"
  vlan_filtering     = true
  mlag_peer_port     = "stack-link"
  mlag_heartbeat     = "5s"
  mlag_priority      = 128
  mlag_init_delay    = "1m"
  mlag_lacp_fallback = false
}
