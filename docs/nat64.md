# NAT64

NAT64 translates IPv6 clients to IPv4 per client subnet, with Jool, a
translation prefix per instance (default `64:ff9b::/96`), and PREF64 router
advertisements from which CLAT on the clients learns the prefix. It is
configured in the NAT64 section of the NAT editor under Routing. Enabling
NAT64 does not remove DHCPv4 or any existing IPv4 address.

## Installation

NAT64 needs the Jool modules of the running kernel. Each Routier release pins
one kernel version per flavor and ships `routier-kernel-<flavor>`, which
depends on that exact kernel, on `jool-tools` and on Jool modules for it
(Alpine's `jool-modules-<flavor>`, or modules built by Routier for flavors
Alpine does not package Jool for, such as `stable`). The package is pulled in
with Routier on a host running that flavor, so `apk upgrade` cannot move the
kernel away from the version the release was built and tested with; the
kernel only changes with a Routier release, and a reboot activates it. Reboot
after such an upgrade before enabling NAT64: the modules only load on the
pinned kernel.

Installing the package does not load Jool or change the configuration;
applying an enabled NAT64 entry loads the module. The NAT editor shows an
installation hint when the Jool tools or the module for the running kernel are
missing. Building packages for other kernels is described in
[building.md](building.md#kernel-pins).

## Configuration

```yaml
nftables:
  nat64:
    public:
      enabled: true
      id: 1
      interface: public
      source: 2001:db8:1::/64
      egress: wg-exit
      pool4: 192.0.2.64
      dns64: true
```

`interface` and `egress` reference configured interface names, or a WireGuard
name for egress. The egress is always explicit: when translated traffic must
use a tunnel, name that tunnel. Set `gateway` for an Ethernet egress; omit it
for a point-to-point tunnel. `source` can be a subnet or a single client's
`/128` for a limited test. `prefix` sets the translation prefix (default
`64:ff9b::/96`); overlapping source ranges on the same ingress need distinct,
non-overlapping prefixes.

`pool4` is one dedicated, unused IPv4 address per entry. It is assigned inside
the translator namespace and masqueraded on the selected egress, and must not
be an existing router address or host route.

The stable numeric `id` must be unique and between 1 and 4095. It reserves:

| Resource | Value |
| --- | --- |
| Network namespace | `routier-nat64-<id>` |
| Router veth | `rn64<id>` |
| Routing table | `64000 + id` |
| Policy rule priority | `20000 + id` |
| Transit network | A dedicated `/30` inside `169.254.64.0/18` |

Apply rejects an occupied routing table or policy priority. Keep these
resources out of manual configuration and other routing managers.

## Generated configuration

Each enabled entry gets an isolated Jool netfilter instance, IPv4 translation
pool, veth pair and routes. Translation uses ports and ICMP identifiers
`61001-65535`, outside Linux's default ephemeral range. Only the selected
ingress interface and IPv6 source range route the NAT64 prefix to that instance. The firewall rejects incorrect
namespace sources and egress paths, and masquerades translated IPv4 on the
selected egress. IPv4 destinations in private, shared, loopback, link-local,
documentation, benchmark, multicast and reserved ranges are blocked.

PREF64 is added to the client interface's existing radvd configuration. Router
advertisements must already be enabled on that interface. The advertised prefix
lifetime is 600 seconds. Advertisement is link-wide even when a test entry limits
translation to one `/128`; other clients on that link cannot use the translator.

With `dns64: true`, Routier adds the source range to BIND's DNS64 clients and DNS
ACL, listens on the client interface's static IPv6 addresses, opens the required
DNS firewall rules and advertises its IPv6 resolver through RDNSS on that link.
DNS64 requires the local recursive resolver on port 53. Views, VRF resolver
instances and VRF egress interfaces are not supported with DNS64. DNSSEC
validation is retained and `break-dnssec` stays disabled.

Routes and the pool4 host route carry route protocol 103. The effective subnet
list is rendered to `/etc/routier/nat64.json` for review.

## Clients in a VRF

Set `vrf` instead of `interface` to translate for clients that reach the router
through a VRF, such as an EVPN fabric whose hypervisors route the segments:

```yaml
vrfs:
  infra:
    table: 2110
nftables:
  nat64:
    infra:
      enabled: true
      id: 11
      vrf: infra
      source: 2001:db8:3::/64
      egress: wan
      gateway: 192.0.2.1
      pool4: 203.0.113.11
routing:
  vrfs:
    infra:
      bgp:
        address_families:
          ipv6-unicast:
            networks: [64:ff9b::/96]
```

The translation prefix is routed in the VRF table to the instance instead of an
IPv6 policy rule. The translator stays in the default VRF, so the router's main
table needs a route that sends the client prefix back into the VRF (for example
`2001:db8:3::/64 dev infra`). Add the prefix to the VRF's BGP `networks` to
announce it, and filter it on sessions that leave the site when every site runs
its own translator. Routier does not advertise PREF64 for VRF clients; the
segment's gateway or the guests supply the prefix. DNS64 is not available in
this mode.

### One exit for several sites

To translate for the same VRF at other sites, list their client prefixes in
`remote_sources` and let the sites reach the prefix through the fabric:

```yaml
nftables:
  nat64:
    dmz:
      enabled: true
      id: 12
      vrf: dmz
      source: 2001:db8:3::/64
      remote_sources: [2001:db8:4::/64, 2001:db8:5::/64]
      egress: wan
      gateway: 192.0.2.1
      egress_address: 192.0.2.4
      pool4: 203.0.113.12
```

An IPv6 policy rule per remote source routes the translated replies in the VRF
table, so the main table needs no route to the remote prefixes.
`egress_address` replaces the masquerade with a fixed address, which
must be an interface address or a VRRP address of this router. With a VRRP
address, announce the prefix only from the router that holds it with
[`vrf_networks`](ha.md#vrf-networks-while-master). Changing
`egress_address` keeps sessions, and established connections keep the address they
started with. Changing `remote_sources` replaces the translator.

Let the prefix leave the site for that VRF only, for example with a route map
entry that permits `evpn vni <l3vni>` ahead of the one that drops the prefix,
and remove the translator and its BGP network at the other sites.

## Apply and removal

Jool must be installed for the running kernel before applying an enabled entry.
Runtime setup precedes the DNS and RA reload. Failed setup removes newly created
instances. Unchanged entries retain their translation state and sessions.

Translation changes replace the affected instance in one apply, releasing conflicting
routes before creating its replacement. Failed setup restores the previous instance.
Renaming an entry or changing DNS64 preserves translation sessions. Removing
an entry reloads DNS and RA configuration before deleting its
namespace and owned routes. Clients can retain the old PREF64 until its 600-second
lifetime expires. Translation sessions do not survive disable, reboot or an
instance replacement. No translator HA state synchronization is provided.

## Verifying

Test with a single client first: an IPv6-only guest namespace or container
with a separate CLAT interface, and a `/128` source entry for it, so the link
and the other clients stay dual stack. Do not add manual Jool, BIND or radvd
overrides alongside this setting.

Check that the client receives PREF64 and that CLAT learns `64:ff9b::/96`
without a configured prefix, then verify native IPv6, IPv4 literals through
CLAT, DNS64 answers for an A-only name, TCP, UDP, ICMP and MTU behaviour, and
that translated traffic leaves through the selected egress only. Disabling the
entry must leave the original IPv4 setup working.

Inspect a configured translator with:

```sh
ip netns exec routier-nat64-1 jool instance display
ip netns exec routier-nat64-1 jool -i routier stats display
ip netns exec routier-nat64-1 jool -i routier session display
ip -6 rule show
ip rule show
nft list table inet routier_nat64
```
