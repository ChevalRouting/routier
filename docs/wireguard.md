# WireGuard

`vpn.wireguard` maps an interface name to a WireGuard definition, rendered to a
`wg-quick` config.

```yaml
vpn:
  wireguard:
    wg0:
      listen_port: 51820
      private_key: <base64>
      addresses: ["10.10.0.1/24"]
      table: "off"
      allow_inbound: true
      peers:
        - name: laptop
          public_key: <base64>
          preshared_key: <base64>
          endpoint: peer.example.com:51820
          allowed_ips: ["10.10.0.2/32"]
          keepalive: 25
```

Interface fields: `listen_port`, `private_key` or `private_key_file` (one
required), `addresses`, `table`, `vrf`, `mtu`,
`pre_up`/`post_up`/`pre_down`/`post_down` hooks, `peers`, and `allow_inbound`
(open the listen port in the firewall input chain). `friend` is a provenance
tag set on friend-derived interfaces (below).

Peer fields: `public_key` (required), `private_key`, `preshared_key` or
`preshared_key_file`, `endpoint` (`host:port`), `allowed_ips`, `keepalive`,
`name`.

The device belongs to routier like any other interface: apply keeps its
VRF membership and its addresses to what the config declares. A hook that
enslaves the device (`ip link set %i master ...`) or adds an address is undone
by the next apply, because the device has no `vrf` and the address is not in
`addresses`. Use the `vrf` and `addresses` fields instead, and static routes
for the peers (below).

Key material can be generated via `POST /api/wireguard/keygen`, and
`POST /api/wireguard/pubkey` derives a public key from a private one. UI:
**Network > VPN > WireGuard**.

## VRF

`vrf` places the device in a VRF declared in `vrfs`. The rendered config
enslaves the device in a `PostUp` hook that runs before your own hooks, then
puts back the `addresses` (enslaving cycles the link, and the kernel drops its
IPv6 addresses when it goes down). Apply checks the membership again after
`wg-quick` and enslaves the device when something moved it. The device then
counts in the firewall `$vrf_<name>_members` set.

`table` must be `off` (or omitted) with a `vrf`: `wg-quick` would install the
peer routes in the main table before the device joins the VRF. Route the peers
with static routes in the VRF instead. Apply installs them after the WireGuard
devices are up and enslaved, so a route with `dev: <wireguard name>` resolves.

### Admin VPN in a VRF

An admin VPN that drops its clients straight into a tenant VRF, with every key
kept in a file outside the config:

```yaml
vrfs:
  services:
    table: 1010

vpn:
  wireguard:
    wg-admin:
      listen_port: 51821
      private_key_file: /etc/wireguard/wg-admin.key
      vrf: services
      addresses: ["203.0.113.242/32"]
      allow_inbound: true
      peers:
        - name: alice
          public_key: <base64>
          preshared_key_file: /etc/wireguard/wg-admin-alice.psk
          allowed_ips: ["10.250.1.2/32", "2001:db8:250:1::2/128"]
          keepalive: 25

routing:
  vrfs:
    services:
      static:
        - { destination: 10.250.1.0/28, type: blackhole }
        - { destination: "2001:db8:250:1::/124", type: blackhole }
        - { destination: 10.250.1.2/32, dev: wg-admin }
        - { destination: "2001:db8:250:1::2/128", dev: wg-admin }
      bgp:
        address_families:
          ipv4-unicast: { networks: [10.250.1.0/28] }
          ipv6-unicast: { networks: ["2001:db8:250:1::/124"] }
```

- `private_key_file` and `preshared_key_file` stay on the router (mode 0600);
  the rendered config loads them with `wg set` in `PostUp`, so no secret ends
  up in the config or the snapshots.
- Each client gets addresses from a slice reserved for the VPN
  (`10.250.1.0/28` and `2001:db8:250:1::/124` here). Its `allowed_ips` lists
  exactly those addresses, and one static route per address sends them to the
  device inside the VRF.
- The blackhole routes cover the whole slice, so addresses without a client
  are dropped instead of following the VRF default, and the BGP `networks`
  statements always find the slice in the RIB: the slice is announced once,
  the per-client routes stay local.
- `addresses` gives the device an address in the VRF, used as the source of
  what the router itself sends to the clients. Clients do not need it as a
  gateway: WireGuard is point to point.

When the client addresses belong to a subnet that already lives on a bridge in
the VRF (rather than a dedicated slice), the hosts on that bridge resolve them
with ARP or NDP: declare them in the bridge's `proxy_neighbors` so the router
answers for them (see [interfaces.md](interfaces.md#proxy-neighbors)). The
per-client static routes stay; the blackholes and `networks` are not needed,
the bridge subnet already being a connected network of the VRF:

```yaml
interfaces:
  services-site-a:
    type: vnet
    select: fabric
    vrf: services
    vnet: { vlan: 210, vni: 10210 }
    addresses: ["10.250.1.1/24", "2001:db8:250:1::1/64"]
    proxy_neighbors: ["10.250.1.2", "2001:db8:250:1::2"]

routing:
  vrfs:
    services:
      static:
        - { destination: 10.250.1.2/32, dev: wg-admin }
        - { destination: "2001:db8:250:1::2/128", dev: wg-admin }
```

The static route is what lets the kernel answer ARP for `10.250.1.2` on
`services-site-a`: it only proxies an IPv4 address routed through another interface.

## Friend-derived interfaces

A WireGuard tunnel between two Routier nodes can be derived from a
[friend](friends.md) instead of being hand-written. The derivation:

- mints a **fresh keypair per side plus one shared preshared key** (the
  friend's ed25519 identity is never used for tunnel crypto),
- addresses the two endpoints from a subnet you supply,
- is **link-only**: `table: off` and `allowed_ips` limited to the peer's
  tunnel address, so no routes are installed,
- tags the interface with `friend: <name>` and pushes the counterpart to the
  friend.

Derived interfaces appear in the WireGuard list badged `derived . <friend>`
and remain ordinary, editable WireGuard config. Removing the friend offers to
cascade-delete them. See [friends.md](friends.md#derived-wireguard).

## Status

`GET /api/wireguard/status` lists each WireGuard interface with its public key
and listen port, and each peer with its configured name, endpoint, allowed IPs,
latest handshake (Unix time, 0 when none yet) and received and sent bytes, as
`wg show all dump` reports them.
