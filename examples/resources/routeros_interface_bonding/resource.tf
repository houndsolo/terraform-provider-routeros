resource "routeros_interface_bonding" "test" {
  name   = "bonding-test"
  slaves = ["ether3", "ether4"]
}
# RouterOS 7.21+ LACP settings for a dual-connected MLAG client bond.
# Use the same mlag_id on both peers; omit it on the MLAG peer link.
resource "routeros_interface_bonding" "mlag_client" {
  name                 = "client-bond"
  slaves               = ["ether5", "ether6"]
  mode                 = "802.3ad"
  lacp_rate            = "1sec"
  mlag_id              = 10
  lacp_system_id       = "02:00:00:00:00:01"
  lacp_system_priority = 65535
}
