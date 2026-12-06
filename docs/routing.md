# Routing

The `routing` section covers static routes and the dynamic protocols rendered
into FRR (BGP, OSPF, OSPF6), plus BFD, policy-based routing, anycast, and IPv6
router advertisements.

## Static routes

```yaml
routing:
  static:
    - destination: 10.0.0.0/8
      via: 192.168.1.254
      metric: 100
    - destination: 2001:db8:1::/48
      dev: lan
    - destination: 192.0.2.1/32
      dev: wan
      scope: link
    - destination: ::/0
      via: fe80::1
      dev: wan
      src: 2001:db8::10
```

Fields per route: `destination` (required), `via`, `dev`, `src`, `metric`,
`scope`, `type`.

`src` is the preferred source address for traffic the router itself sends over
the route. It must be in the same address family as the destination and
assigned to one of the router's interfaces, otherwise the kernel rejects the
route. Forwarded traffic keeps its original source.

`scope` is one of `global`, `link`, `host`, or `site`. Use `link` for a
directly-reachable destination that has no gateway (`dev` only).

`type` turns a route into a kernel `blackhole`, `unreachable`, or `prohibit`
route. A typed route takes no `via`, `dev`, `src`, or `scope`. A `blackhole`
silently drops what it matches; `unreachable` and `prohibit` answer with an
ICMP error. Covering the private ranges keeps traffic for networks the router
does not know from following the default route, while any connected, static,
or BGP route that is more specific still wins:

```yaml
routing:
  static:
    - { destination: 10.0.0.0/8, type: blackhole }
    - { destination: 100.64.0.0/10, type: blackhole }
    - { destination: 172.16.0.0/12, type: blackhole }
    - { destination: 192.168.0.0/16, type: blackhole }
```

### Routes in a VRF and through another VRF

`routing.vrfs.<vrf>.static` takes the same fields and installs the routes in
that VRF's table. `dev` may name a VRF device, in a VRF table or in the default
one, with no `via`: the lookup then continues in that VRF's table, so the
target VRF's connected, static and EVPN-learned routes pick the path. This is
how a prefix of a VRF is made reachable from the default VRF:

```yaml
routing:
  static:
    - { destination: 2001:db8:200::/48, dev: customers }
```

A route cannot point a VRF at its own device. Give such a default an explicit
`metric` when the VRF also learns a default through BGP or EVPN: the kernel
installs an IPv6 route without a metric at 1024, behind FRR's metric 20, and an
IPv4 one at 0.

The packet is forwarded once. The `forward` chain sees it with the VRF it
arrived in as `iifname` and the target VRF device as `oifname`, with its
original addresses; the continued lookup runs only the `output` and
`postrouting` hooks, which see the final device. Conntrack keeps a single entry
for the flow, so stateful rules apply and a masquerade on the egress device
still translates the source. The VRF devices are available to rules as
`$vrf_<name>_interfaces`.

#### Example: a turnaround VRF

Two VRFs whose defaults point out a WAN reach each other only if the upstream
router sends the traffic back, which many access routers do not do between two
addresses of their own LAN. A third VRF, with no interfaces, can do that
turnaround on the router instead, while the VRFs still import none of each
other's routes:

```yaml
vrfs:
  infra: { table: 1010 }
  customers: { table: 1020 }
  interco: { table: 1090 }

routing:
  static:
    - { destination: 2001:db8:200::/48, dev: customers }
    - { destination: 2001:db8:100::/48, dev: infra }
    - { destination: 10.10.0.0/16, dev: infra }
  vrfs:
    infra:
      static:
        - { destination: "::/0", dev: interco, metric: 1 }
        - { destination: 0.0.0.0/0, dev: interco, metric: 1 }
    customers:
      static:
        - { destination: "::/0", dev: interco, metric: 1 }
    interco:
      static:
        - { destination: 2001:db8:100::/48, dev: infra }
        - { destination: 10.10.0.0/16, dev: infra }
        - { destination: 2001:db8:200::/48, dev: customers }
        - { destination: "::/0", via: fe80::1, dev: wan }
        - { destination: 0.0.0.0/0, via: 192.0.2.1, dev: wan }

nftables:
  defines: |
    define core6 = 2001:db8:100::/48
  chains:
    forward:
      rules: |
        ct state established,related accept
        iifname $wan_interfaces oifname $vrf_customers_interfaces accept
        iifname $vrf_infra_interfaces oifname $vrf_interco_interfaces accept
        iifname $vrf_customers_interfaces oifname $vrf_interco_interfaces ip6 daddr != $core6 accept
        iifname $vrf_customers_interfaces oifname $vrf_interco_interfaces ip6 daddr 2001:db8:100::25 tcp dport 25 accept
    postrouting:
      rules: |
        oifname $wan_interfaces ip saddr 10.10.0.0/16 masquerade
```

Each VRF sends its default into `interco`, which routes the VRFs' prefixes
back into them and holds the real default toward the WAN. Traffic between the
two VRFs crosses `interco` like traffic from the internet, and the forward
rules filter it where it enters (`oifname $vrf_interco_interfaces`). A rule
that used to match the WAN as `oifname` for traffic leaving a VRF matches
`interco` instead.

The prefixes in `interco` can be aggregates that cover the same VRF at other
sites: the VRF's own table holds the EVPN routes toward them. An address inside
an aggregate that the VRF does not know follows its default back into
`interco`; the kernel detects the loop and drops the packet, logging `Dead loop
on virtual device`. An `unreachable` route for the aggregate in the VRF
answers such packets with an ICMP error instead.

Replies from the internet still arrive on the WAN in the default VRF, so the
default VRF keeps a route into each VRF for its prefixes that talk to the
internet, as in the top-level `static` above. For masqueraded IPv4 that
includes the private source prefixes, since replies are translated back before
the routing decision.

## BGP

```yaml
routing:
  bgp:
    asn: 65001
    router_id: 192.0.2.1
    allow_inbound: [wan]
    neighbors:
      - { ... }
    address_families: { ... }
    prefix_lists: { ... }
    route_maps: { ... }
```

Key fields: `asn` (required), `router_id`, `neighbors`, `address_families`,
`prefix_lists`, `route_maps`, and the toggles `no_ebgp_requires_policy`,
`no_default_ipv4_unicast`, `no_import_check`.

### Prefix lists

A prefix list entry has a `seq`, an `action` (`permit` or `deny`), a `prefix`,
and optional `ge` and `le` length bounds. An entry with an IPv4 prefix renders
as an FRR `ip prefix-list` entry, and an entry with an IPv6 prefix as an
`ipv6 prefix-list` entry. A route map matches IPv6 entries with
`ipv6 address prefix-list`. The following accepts an IPv6 anycast /128 from a
neighbor:

```yaml
routing:
  bgp:
    neighbors:
      - address: 2001:db8:100::10
        remote_asn: 65100
        address_families:
          ipv6-unicast:
            route_map_in: ANYCAST-IN
    prefix_lists:
      ANYCAST-V6:
        - { seq: 10, action: permit, prefix: "2001:db8:53::10/128" }
    route_maps:
      ANYCAST-IN:
        - { seq: 10, action: permit, match: { "ipv6 address prefix-list": ANYCAST-V6 } }
```

A list can mix both families. It then renders as an `ip prefix-list` and an
`ipv6 prefix-list` with the same name, which FRR keeps apart:

- `ip address prefix-list` matches only the IPv4 entries, and
  `ipv6 address prefix-list` only the IPv6 entries.
- A neighbor's `prefix_list_in` or `prefix_list_out` uses the entries of the
  address family it is set in.
- Sequence numbers stay unique across the whole list.

Prefix lists imported from friends follow the same rules.

### Neighbor policy wrappers

In the default BGP instance, every activated neighbor and address family is
bound to two Routier route-maps, `ROUTIER-IN-<neighbor>-<family>` and
`ROUTIER-OUT-<neighbor>-<family>`, instead of the user's map. The neighbor
part replaces every character other than letters, digits and `-` with `_`, so
`192.0.2.1` in `ipv4-unicast` gives `ROUTIER-OUT-192_0_2_1-ipv4-unicast`. Each
wrapper is built in fixed slots:

| Sequence | Entry |
|----------|-------|
| 100 to 999 | Routier hooks that run before the user's rules |
| 1000 | `call` the user's map: the neighbor's `route_map_in`/`route_map_out`, else the address family's |
| 2000 to 8999 | Routier hooks that run after the user's rules |
| 9999 | the final entry |

- When the user has a map, a route the user's map denies is dropped, and the
  final `permit` is only reached by routes the user's map permits.
- When the user has no map for that direction, the wrapper is a single
  `deny 9999`: nothing is accepted or advertised without a user rule, for eBGP
  and iBGP alike.
- Every hook map ends with a catch-all permit, so a hook only changes the
  routes it matches. The VRRP BGP prepend (see [ha.md](ha.md)) is the first
  hook, running before the user's outbound rules.
- BGP instances in VRFs keep binding the user's maps directly.

Moving neighbors onto the wrappers rebinds their route-maps in one FRR reload.
FRR applies the change with a soft refresh, without resetting the sessions.

### Kernel route map

`kernel_route_map` in the `ipv4-unicast` or `ipv6-unicast` address family of
`routing.bgp` names a route map that zebra applies when it installs BGP routes
in the kernel. It renders as `ip protocol bgp route-map` or
`ipv6 protocol bgp route-map`. The usual case is `set src`, so traffic the
router originates leaves from its loopback, which every peer that learns the
loopback can route back to, instead of from whichever interface address the
route uses:

```yaml
routing:
  bgp:
    route_maps:
      LOOPBACK-SRC:
        - { seq: 10, action: permit, match: { interface: eth4 } }
        - { seq: 20, action: permit, set: { src: 192.0.2.1 } }
    address_families:
      ipv4-unicast:
        kernel_route_map: LOOPBACK-SRC
```

- A route the map denies is not installed in the kernel, so end the map with a
  permit.
- The source must be an address on the router.
- Keep the interface address for routes through peers that do not learn the
  loopback, as the first entry does for `eth4`.

`allow_inbound` lists the interfaces on which BGP and BFD are accepted by the
firewall: BGP on TCP 179, and single-hop BFD on UDP 3784 (control) and 3785
(echo), so `bfd: true` neighbors on those interfaces need no extra rule.
Acceptance is scoped to those interfaces and their subnets, so enabling BGP
does not open these ports anywhere else (see [firewall.md](firewall.md)).

The firewall sees traffic received on a VRF member as arriving on the VRF
device, so for an interface with `vrf` set the rule matches the VRF
(`iifname "<vrf>"`) and keeps the scope to that interface's subnets. The
subnets of an interface include the prefixes of its `vnet.gateway.ips`. An
interface listed under `routing.vrfs.<vrf>` must belong to that VRF.

Multihop BFD (UDP 4784) is added on an interface only when a neighbor of the
same BGP instance has `bfd: true`, `ebgp_multihop` above 1 and an address in
that interface's subnets: FRR runs such a session as multihop even on a shared
link. Other multihop peers are not on a connected subnet, so a subnet-scoped
rule could not admit them anyway; their source and path are only known to the
operator, who adds that rule in the firewall.

## OSPF / OSPFv3

```yaml
routing:
  ospf:
    router_id: 192.0.2.1
    areas: [ ... ]
    passive_interfaces: [lan]
    redistribute: [connected, static]
    default_information_originate: true
    allow_inbound: [core]
```

`ospf6` is the IPv6 counterpart. Like BGP, `allow_inbound` scopes firewall
acceptance to the named interfaces, and matches the VRF device for VRF members.

## BFD

`routing.bfd` defines BFD profiles that BGP/OSPF neighbors reference for fast
failure detection. Enabling BFD adds the `bfdd` daemon to FRR; Routier
restarts FRR when the daemon set changes, so a newly enabled daemon actually
starts.

## Policy-based routing (PBR)

```yaml
routing:
  pbr:
    nexthop_groups: { ... }
    maps: { ... }
    policies: { ... }
```

- `nexthop_groups` - named groups of nexthops.
- `maps` - ordered match/action entries. Each entry matches on `match_src`
  and `match_dst`, and takes exactly one action: `set_nexthop`,
  `set_nexthop_group`, or `set_vrf`.
- `policies` - bind a map to an interface, by logical name. The map applies
  to traffic arriving on that interface; traffic the router sends itself, and
  traffic for the router's own addresses, is not affected.

Entries are evaluated by ascending `seq`, and the first match wins.
`set_vrf: unchanged` sends the matched traffic back to the interface's own
routing table, which is how a map excludes destinations from a broader rule.
`set_vrf` also accepts a VRF declared in `vrfs`.

A nexthop does not have to be directly connected: FRR resolves it through
the routing table. Pointing it at a remote router's loopback learned over
BGP makes the rule follow that router: when the BGP route goes away, the
rule's table empties and traffic falls back to the main table.

The following map sends one host's internet traffic out through the router
whose loopback is `198.51.100.11`, while every private destination keeps normal
routing:

```yaml
routing:
  pbr:
    maps:
      EGRESS:
        - { seq: 10, match_dst: 10.0.0.0/8, set_vrf: unchanged }
        - { seq: 11, match_dst: 100.64.0.0/10, set_vrf: unchanged }
        - { seq: 12, match_dst: 172.16.0.0/12, set_vrf: unchanged }
        - { seq: 13, match_dst: 192.168.0.0/16, set_vrf: unchanged }
        - { seq: 100, match_src: 192.0.2.56/32, set_nexthop: 198.51.100.11 }
    policies:
      public: EGRESS
```

The exit router must forward and NAT the steered traffic, and the router
receiving the replies must accept them on the tunnel: strict reverse-path
filtering (`rp_filter=1`) on the tunnel drops them, because its own route
back to the internet points elsewhere. The kernel applies the higher of the
`all` and per-interface values, and Routier creates tunnels after it applies
sysctls, so set loose mode through `all`:

```yaml
sysctl:
  net.ipv4.conf.all.rp_filter: "2"
```

UI: **Network > Routing**, with tabs for static, BGP, OSPF, PBR, and the rest.
The dashboard BGP card deep-links to the BGP neighbors tab.

## EVPN

BGP supports the `l2vpn-evpn` address family globally and inside a VRF.
Neighbors are activated through their existing `address_families` map. Typed
family options cover VNI advertisement, default-gateway and SVI advertisement,
IPv4/IPv6 unicast advertisement, and import/export route targets:

```yaml
routing:
  bgp:
    asn: 65001
    router_id: 192.0.2.1
    neighbors:
      - address: 192.0.2.2
        remote_asn: 65002
        address_families:
          l2vpn-evpn: {}
    address_families:
      l2vpn-evpn:
        advertise_all_vni: true
        advertise: [ipv4-unicast]
        route_target_import: [65001:100]
        route_target_export: [65001:100]
```

For a VRF with an `l3vni` (see [interfaces.md](interfaces.md#vrfs)), a BGP
instance in that VRF advertises its prefixes as EVPN type-5 routes; the
global instance keeps the neighbors:

```yaml
routing:
  vrfs:
    blue:
      bgp:
        asn: 65001
        router_id: 192.0.2.1
        address_families:
          ipv4-unicast:
            redistribute: [connected]
          l2vpn-evpn:
            advertise: [ipv4-unicast]
```

`import_vrf` leaks routes between BGP instances (`default` is the global one);
`import_vrf_route_map` filters what is imported, for example only a default
route into a VRF. A VRF with an L3VNI also advertises what it leaked, so other
routers learn a second copy of each leaked route; `set: { weight: "100" }` in
the import route-map keeps every router on its own local copy. Only host routes
learned from EVPN type-2 leak onward: prefixes imported as type-5 do not, so leak
a whole subnet with a route target import instead:

```yaml
routing:
  bgp:
    prefix_lists:
      DEFAULT: [{ seq: 10, action: permit, prefix: 0.0.0.0/0 }]
    route_maps:
      ONLY-DEFAULT: [{ seq: 10, action: permit, match: { ip address prefix-list: DEFAULT } }]
    address_families:
      ipv4-unicast: { networks: [0.0.0.0/0], import_vrf: [blue] }
  vrfs:
    blue:
      bgp:
        address_families:
          ipv4-unicast: { import_vrf: [default], import_vrf_route_map: ONLY-DEFAULT }
```

## Anycast and RADVD

- `routing.anycast` - advertise anycast prefixes (works with BGP).
- `routing.radvd` - IPv6 router advertisements per interface.

`nat64_prefixes` advertises the NAT64 prefix (PREF64, RFC 8781) so IPv6-only
hosts running CLAT, or 464XLAT clients such as Android and iOS, learn where to
send IPv4 traffic. The prefix length must be 32, 40, 48, 56, 64 or 96, and the
lifetime, in seconds, at most 65528 (radvd's default when omitted). The NAT64
translator itself is not part of this setting.

```yaml
routing:
  radvd:
    interfaces:
      lan:
        adv_send_advert: true
        nat64_prefixes:
          - prefix: 64:ff9b::/96
            lifetime: 1800
```

VRRP failover and conntrackd live under the `ha:` section (see
[high availability](ha.md)).
