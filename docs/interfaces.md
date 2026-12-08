# Interfaces, VLANs, bridges, VRFs

## Interfaces

`interfaces` maps a logical name to an interface definition. The physical
device is chosen by a `select` expression (by name, index, or MAC), so the
same config remains portable across hardware: `wan` stays `wan` even when the
NIC becomes `eth2` on the next box.

```yaml
interfaces:
  wan:
    select: name=eth0
    addresses: [dhcp]
    mtu: 1500
  lan:
    select: name=eth1
    addresses: ["192.168.1.1/24", "2001:db8::1/64"]
```

Fields:

- `select` - how to match the physical NIC (required).
- `addresses` - list of CIDRs, or the keywords `dhcp`, `dhcp4`, `dhcp6`,
  `slaac`. Static CIDRs feed the firewall `$me`/`$<iface>_network` variables.
- `proxy_neighbors` - IPv4 and IPv6 addresses the router answers ARP and NDP
  for on this interface (see below).
- `dhcp_options` - extra DHCP client options.
- `mtu` - interface MTU.
- `vrf` - place the interface in a named VRF.
- `vlan` - tag the interface as a VLAN subinterface (see below).
- `bridge` - turn the interface into a bridge (see below).
- `bond` - aggregate several NICs into a bond (see below).
- `offload` - NIC features to force on or off (see below).
- `rx_flow_hash` - receive hash fields per flow type (see below).

### NIC offloads and receive hashing

`offload` and `rx_flow_hash` tune the network card through `ethtool`. They
work on physical NICs and on bonds or VLANs whose feature flags the kernel lets
you change. Only settings that differ from the current state are changed, so
an apply that changes nothing never resets a link.

```yaml
interfaces:
  core1:
    select: mac(02:00:00:00:da:f4)
    rx_flow_hash:
      udp4: sdfn
      udp6: sdfn
  core:
    type: bond
    bond:
      members: [core1, core2]
    offload:
      tx-udp_tnl-csum-segmentation: false
```

- `offload` maps an `ethtool -k` feature name to `true` (on) or `false` (off).
- `rx_flow_hash` maps a flow type (`tcp4`, `udp4`, `tcp6`, `udp6`, ...) to the
  `ethtool -N rx-flow-hash` field letters: `m` L2 destination, `v` VLAN tag,
  `t` L3 protocol, `s` source IP, `d` destination IP, `f` source port,
  `n` destination port. `sdfn` hashes UDP on addresses and ports, which spreads
  several WireGuard tunnels between the same two hosts over all receive queues.

`routier plan` lists every setting under `--- ethtool -> interfaces ---` with
the current value and whether apply will change it. Settings are applied on
every apply, including the boot apply, so they survive a reboot.

### Proxy neighbors

`proxy_neighbors` makes the router answer ARP requests and IPv6 neighbor
solicitations on the interface for addresses that live elsewhere, typically
clients of a VPN that took addresses from the interface's subnet. Each entry is
a single IPv4 or IPv6 address (no prefix length).

```yaml
interfaces:
  services-site-a:
    type: vnet
    select: fabric
    vrf: services
    vnet:
      vlan: 210
      vni: 10210
    addresses: ["198.51.100.1/24", "2001:db8:250:1::1/64"]
    proxy_neighbors: ["198.51.100.2", "2001:db8:250:1::2"]
    bridge:
      members: [site_a_port]
```

Apply installs each entry as a kernel proxy neighbor on the interface's device
(the equivalent of `ip neigh add proxy <address> dev <device>`) and removes the
proxy neighbors it finds on interfaces routier manages but the config no longer
lists, so edits and rollbacks converge. For an interface with at least one IPv6
entry, apply sets `net.ipv6.conf.<device>.proxy_ndp` to 1, and back to 0 when
the IPv6 entries go; a value for that key under `sysctl` takes precedence. A
`vnet` takes its proxy neighbors on its bridge, inside its VRF; the
`vxlan-bridge` transport takes none.

The kernel only answers for a proxied address when forwarding is on (it is on
a router) and, for IPv4, only when it has a route to the address through
another interface: an IPv4 proxy entry stays silent while the route to that
address points back at the interface itself or is missing. In a VRF, that route
lives in the VRF table, for example a static route with `dev:` pointing at the
WireGuard device the client sits behind (see
[wireguard.md](wireguard.md#admin-vpn-in-a-vrf)). IPv6 proxy entries need no
route but need `proxy_ndp`. The kernel delays answers to multicast requests by
up to `proxy_delay` (0.8 s by default).

VRRP failover groups live under `routing.vrrp` and reference an interface by
name (see [routing](routing.md)).

API: `GET/PUT /api/v1/sessions/{id}/interfaces`, plus per-item routes for
get/put/delete. UI: **Network › Interfaces**.

## VLANs

A VLAN is its own interface with `type: vlan`. `select` names the parent
interface (by its logical name) and `vlan.id` is the tag. It carries its own
`addresses`, `mtu`, and `vrf` like any other interface, and its logical name
becomes the device name:

```yaml
interfaces:
  lan:
    select: name=eth1
  servers:
    type: vlan
    select: lan
    addresses: ["10.0.0.1/24"]
    vlan:
      id: 100
```

Fields:

- `select` - parent interface, referenced by its logical name (required).
- `vlan.id` - VLAN tag, 1-4094 (required).

## Bridges

`bridge` turns an interface into a Linux bridge with `members` and optional
`stp`.

When the `br_netfilter` module is loaded (for example on a host that also runs
Docker), Linux sends bridged frames through the IP firewall, where the forward
policy drops them. With a `bridge`, `vxlan-bridge` or `vnet` configured, Routier
sets `net.bridge.bridge-nf-call-iptables`, `-ip6tables` and `-arptables` to 0,
unless `sysctl` sets them.

## Bonds

A bond is a virtual interface with `type: bond` whose members are listed by
their logical names:

```yaml
interfaces:
  eth0:
    select: name=eth0
  eth1:
    select: name=eth1
  bond0:
    type: bond
    addresses: ["10.0.0.1/24"]
    bond:
      mode: 802.3ad
      members: [eth0, eth1]
      miimon: 100
      xmit_hash_policy: layer3+4
      lacp_rate: fast
```

Fields:

- `members` - member interfaces, referenced by logical name (required).
- `mode` - `balance-rr` (default), `active-backup`, `balance-xor`,
  `broadcast`, `802.3ad` (LACP), `balance-tlb`, or `balance-alb`.
- `miimon` - link monitoring interval in milliseconds.
- `xmit_hash_policy` - transmit hash for `balance-xor` and `802.3ad`:
  `layer2`, `layer2+3`, `layer3+4`, `encap2+3`, `encap3+4`, or `vlan+srcmac`.
- `lacp_rate` - `slow` or `fast`, `802.3ad` only.
- `updelay` / `downdelay` - milliseconds to wait before enabling or disabling a
  member after a link change; both require `miimon`.
- `min_links` - minimum active members for the bond to carry traffic
  (`802.3ad` only).
- `primary` - preferred member for `active-backup`, `balance-tlb`, and
  `balance-alb`.

## VRFs

`vrfs` maps a VRF name to a routing `table` number. Interfaces reference a
VRF via their `vrf` field, and routing protocols can run per-VRF
(`routing.vrfs`).

Routier keeps VRFs apart: each VRF table ends with an `unreachable default`
route (IPv4 and IPv6) at a very high metric, so a configured default route in
the VRF takes precedence, and the `local` rule moves after the VRF rule, so a
host in a VRF cannot reach the router's addresses in other tables. When Kea serves an interface that is in a VRF,
Routier sets `net.ipv4.ip_nonlocal_bind` and `net.ipv6.ip_nonlocal_bind` to 1
(unless `sysctl` sets them) so Kea can bind that interface's address.

```yaml
vrfs:
  blue:
    table: 100
```

A VRF shared across EVPN sites gets an `l3vni`: the VNI that carries its
routed traffic between VTEPs, the `vxlan-bridge` it uses, and an internal
transport VLAN on that bridge (unique per bridge, like VNet VLANs):

```yaml
vrfs:
  blue:
    table: 100
    l3vni:
      vni: 5000
      transport: fabric
      vlan: 3999
```

Routier creates the SVI (a VLAN device on the transport bridge, in the VRF),
maps the VLAN to the VNI on the bridge's VXLAN device, and declares the VNI in
FRR (`vrf blue` / `vni 5000`). Advertise the VRF's prefixes with a BGP instance
in the VRF (see [routing.md](routing.md#evpn)).

Routes leaked between VRFs return through another VRF's SVI, which reverse path
filtering drops, even in loose mode. Routier sets `rp_filter` to 0 on each L3VNI
SVI unless `sysctl` sets that key. The kernel applies the higher of
`net.ipv4.conf.all.rp_filter` and the device value, so leaking also needs
`all` at 0, with the filter set per device where it is wanted:

```yaml
sysctl:
  net.ipv4.conf.all.rp_filter: "0"
  net.ipv4.conf.eth0.rp_filter: "2"
```

### Addresses in a VRF

A service that listens inside a VRF needs a local address in that VRF. A
`dummy` interface needs no NIC (`select` is not used) and keeps the address up
whatever the state of the links:

```yaml
interfaces:
  api-core:
    type: dummy
    vrf: infra
    addresses: [192.0.2.10/32]
```

The device is named after the logical name, so it must be a valid interface
name of at most 15 characters. Clients in the VRF must have a route to it, for
example announced by a BGP instance in the VRF. `web.vrf_listeners` serves the API and UI on such an
address ([web-tls.md](web-tls.md#listening-in-a-vrf)), and
`dns.server.vrfs.<vrf>.listen` can use one for a resolver in the VRF
([dns.md](dns.md#resolvers-in-vrfs)).

### Addresses on the VRF device

`addresses` on a VRF puts addresses on the VRF device itself:

```yaml
vrfs:
  blue:
    table: 100
    addresses: [192.0.2.5/32, 2001:db8::5/128]
```

When the kernel picks the source address for traffic the router originates in
the VRF (routing daemons, `ip vrf exec`, services bound to the VRF) and the
outgoing interface has no address of its own, it prefers the VRF device's
addresses over those of the other interfaces in the VRF. Use them to choose the
source of that traffic, since a route `src` does not apply to sockets bound to a
VRF. If such an address reaches the internet through another VRF, add a route
back to it in the default VRF.

Routier removes addresses that are no longer listed from the VRF device, and
keeps link-local and loopback addresses. An address listed here cannot also be
on an interface in the same VRF. The addresses are part of `$me` / `$me6` and
of `$vrf_<name>_address` / `$vrf_<name>_address6` in the firewall.

## VXLAN

A VXLAN is declared as a virtual interface and can be used anywhere an interface
name is accepted, including as a bridge member:

```yaml
interfaces:
  vxlan100:
    type: vxlan
    mtu: 1450
    vxlan:
      vni: 100
      local: 192.0.2.1
      vtep: underlay
      port: 4789
      learning: false
  br100:
    type: bridge
    bridge:
      members: [vxlan100, tenant100]
```

`vni` is required and must be between 1 and 16777215. `local` selects the
source VTEP address. `vtep` selects the underlay interface by logical or device
name. Use either `remote` for a unicast flood endpoint or `group` for a multicast
group. The UDP port defaults to 4789 and MAC learning defaults to true; EVPN
fabrics normally set `learning: false`.

## VXLAN bridges and VNets

Use `type: vxlan-bridge` for a shared EVPN transport and `type: vnet` for
networks that need an IP address or local bridge members:

```yaml
interfaces:
  tenant_port:
    select: eth1
    mtu: 1450
  fabric:
    type: vxlan-bridge
    mtu: 1450
    vxlan:
      local: 192.0.2.10
      port: 4789
  servers:
    type: vnet
    select: fabric
    mtu: 1450
    vnet:
      vlan: 200
      vni: 10200
    addresses: ["10.20.0.1/24"]
    bridge:
      members: [tenant_port]
```

`fabric` is a VLAN-aware Linux bridge with an automatically named SVD.
`servers` is an untagged Linux bridge. Routier creates a managed veth pair
between them, with its transport-side port in VLAN 200. This makes local
MACs visible in the transport bridge's VLAN FDB for FRR EVPN advertisement.
VM TAP interfaces can attach directly to `servers` without a VLAN tag.
Apply preserves externally attached, unmanaged TAP interfaces.

VNet `select` must reference a `vxlan-bridge`. `vnet.vlan` is an internal
transport VLAN (1-4094); `vnet.vni` is the VXLAN identifier (1-16777215).
VLANs must be unique per transport and VNIs must be unique across VNets.
A VNet supports normal `addresses`, `vrf`, `mtu`, and optional
`bridge.members`. Its MTU inherits the transport MTU if omitted and cannot
exceed it. A VNet VRF controls its local IP interface. Routing between VNets
and sites through an EVPN L3VNI needs a routed gateway (see
[Anycast gateway](#anycast-gateway)).

The transport requires an explicit overlay `mtu` and a locally assigned,
reachable `vxlan.local` address.
Optional `vxlan.vtep` selects the underlay interface. Routier forces external
metadata mode and disables SVD MAC/VTEP learning; remote endpoints are
installed by FRR, with no static peers. Enable `advertise_all_vni` in the
BGP EVPN configuration. Addresses and VRFs belong on VNets, not the transport.
Each transport claims its UDP port, so do not share that port with another
VXLAN device. Generated devices are removed when their configuration is
removed, and obsolete VLAN-to-VNI mappings are reconciled on apply.

### Anycast gateway

When a VNet is stretched over several sites, `vnet.gateway` gives every site
the same gateway address and MAC, so hosts use their local gateway wherever
they are. It comes in two forms, chosen by how `gateway.ips` is written.

#### Routed gateway (symmetric IRB)

Give the IPs with their prefix length to make the router one more distributed
anycast gateway of the segment, like EVPN hypervisors running symmetric IRB:

```yaml
  infra-site-a:
    type: vnet
    select: evpn
    vrf: infra
    mtu: 1350
    bridge:
      members: [infra-v100]
    vnet:
      vni: 10100
      vlan: 100
      gateway:
        ips: [10.20.0.1/24, "2001:db8:20::1/64"]
        mac: 02:00:00:0a:bc:01
```

The VNet's device (`infra-site-a`) becomes the SVI of the segment: a VLAN device
on the transport bridge with the VNet VLAN, in the VNet VRF, with
`gateway.mac` as its MAC and `gateway.ips` as its addresses (without duplicate
address detection). The transport bridge carries the VLAN itself and holds the
gateway MAC as a local entry in that VLAN. The members, the access veth and
externally attached TAPs move to a generated Linux bridge (`rtl` followed by a
hash of the VNet name), which stays in the VRF and answers ARP only for its own
addresses (`arp_ignore=1`), so it never answers for the gateway. Firewall
rules, DHCP, router advertisements and proxy neighbors that name the VNet now
apply to the SVI.

With the SVI on the transport bridge, FRR puts the VNI in the VNet VRF, learns
ARP and ND of local hosts on the SVI, advertises them as type-2 routes with
their IP, the VRF's L3VNI and router MAC, and installs remote hosts as `/32`
and `/128` routes through the L3VNI. Those host routes win over the connected
subnet, so routed traffic to a host behind another VTEP leaves through the
L3VNI and is never bridged over the L2VNI. Without a routed gateway,
`show evpn vni` shows the VNI in the default tenant VRF with no ARP. The VNet
VRF needs an `l3vni` on the same transport, and `advertise_all_vni` must be set
in the BGP EVPN configuration (see [VRFs](#vrfs)).

The gateway MAC is shared by every gateway of the segment, routers and
hypervisors: hosts keep the gateway's ARP or ND entry when they move between
VTEPs. Set `gateway.mac` to the MAC the hypervisors use on that segment, it
defaults to `02:cb` followed by the VNI and `01`. Because every VTEP owns that
MAC and the gateway IPs, they must not cross the fabric: the
`bridge routier_anycast` table drops at the SVD frames from the gateway MAC in
both directions, frames to it, and ARP requests and neighbor solicitations for
the gateway IPs in both directions, including those delivered to the SVI. The
gateway itself is never advertised in EVPN (`advertise_svi_ip` and
`advertise_default_gateway` stay off).

Validation refuses a routed gateway without `vrf`, with a VRF whose `l3vni`
uses another transport, with an IP that is the subnet address, a host prefix
or overlaps another gateway IP, a mix of IPs with and without prefix length,
and a MAC that is the MAC of an interface selected with `mac(...)`. Apply
refuses a gateway MAC that another link of the router already carries.
`addresses` stays optional and must be other addresses of a gateway subnet with
the same prefix length; they share the gateway MAC.

Switching a VNet to or from a routed gateway replaces its device (the bridge
becomes a VLAN device or back), which briefly interrupts the segment on that
router. Limitations: a host behind another VTEP that has never sent a frame is
unreachable from this router until it speaks, because the router's ARP request
leaves from the gateway MAC and stays on the site; the ARP and ND drops at the
SVD match the gateway IPs in every VLAN of the transport, so two segments of
different VRFs on one transport must not reuse a routed gateway IP for a
gateway that lives elsewhere.

#### Local gateway

Bare IPs keep the gateway on this site without routing through the VRF's
L3VNI:

```yaml
  servers:
    type: vnet
    select: fabric
    vnet:
      vlan: 200
      vni: 10200
      gateway:
        ips: [10.20.0.1, "2001:db8:20::1"]
    addresses: ["10.20.0.2/24", "2001:db8:20::2/64"]
```

Each routier keeps its own address in `addresses` (use a different one per
site) and puts the gateway IPs on a generated macvlan of the VNet bridge, as
host addresses (`/32`, `/128`, without duplicate address detection). The MAC is
`02:cb` followed by the VNI and `01` unless `gateway.mac` sets another
unicast address; use the same one on every site. A `bridge routier_anycast`
nftables table drops frames from or to that MAC and ARP requests for the
gateway at the transport port, so the gateway never crosses the fabric and EVPN
never advertises it. The VNet bridge and the gateway answer ARP only for their
own addresses (`arp_ignore=1`), and the gateway uses loose reverse path
filtering because replies leave through the bridge. Hand the gateway address
to hosts as their router, for example in the DHCP subnet `gateway`. Without an
SVI on the transport bridge, FRR keeps the VNI in the default tenant VRF, so
traffic routed to a host behind another VTEP would be bridged and dropped: use
the routed form for symmetric IRB.

For an underlay MTU of 1500, use an overlay MTU of 1450 with IPv4 VTEPs or
1430 with IPv6 VTEPs. IPv6 VTEPs also require compatible FRR versions on all
EVPN participants. Set attached physical and guest interfaces accordingly.

## Tunnels

Interfaces with `type: tunnel` define IP tunnels (GRE, IPIP, etc.).

```yaml
interfaces:
  gre-office:
    type: tunnel
    mode: gre
    local: 203.0.113.1
    remote: 203.0.113.2
    addresses: ["10.255.0.1/30"]
    ttl: 64
    mtu: 1476
```

Fields: `mode` (required), `local`, `remote`, `ttl`, `addresses`, `mtu`.

UI: **Network › Interfaces**.
