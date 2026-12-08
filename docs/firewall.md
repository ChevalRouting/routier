# Firewall (nftables)

Routier **owns** a dual-stack `table inet routier` and its base chains. You
contribute rules into those chains; Routier owns the table, the chains, their
type/hook/priority, and the mandatory rules, and it automatically allows the
traffic that enabled features need.

## Model

```yaml
nftables:
  defines: |
    define my_set = { 10.0.0.0/8, 2001:db8::/48 }
  chains:
    input:
      policy: drop
      rules: |
        ct state established,related accept
        ip saddr $lan_network tcp dport 22 accept
    forward:
      rules: |
        ct state established,related accept
        ct state invalid drop
  include:
    - /etc/routier/extra.nft
```

- `defines` - raw nft `define` lines emitted before the ruleset.
- `chains.<name>` - one of the owned chains: `input`, `forward`, `output`
  (filter) and `prerouting`, `postrouting` (nat).
  - `policy` - override the chain's default policy (`accept`/`drop`).
  - `rules` - a raw nft rule block, preserved verbatim (stored as a YAML block
    scalar so indentation survives), appended after Routier's own rules.
  - `files` - paths to files of raw rule lines appended to the chain.
  - `managed` - an optional structured (UI-friendly) form of individual rules.
- `include` - complete nft files rendered as-is, with their own tables and
  chains.

A note on rule semantics: `accept` is terminal only within its chain, and only
`drop` is globally terminal. This is why Routier owns the base chains and
emits its rules before yours.

## At boot

Before the configuration is read and any interface comes up, the boot service
loads a minimal `table inet routier` built from the shipped defaults: both
`input` and `forward` drop, except established traffic, ICMP, management
(`ssh` and 8080, from anywhere) and VRRP, which keeps a starting HA node from
claiming the virtual addresses. The configured ruleset replaces it atomically.
When the boot apply fails, the minimal firewall stays in place. It is never
loaded over an existing `table inet routier`.

A router with VRRP configured that fails to boot before its configured ruleset
is loaded also stops keepalived and FRR, so that the HA peer takes over instead
of traffic being routed to a node that drops it. A successful
`rc-service routier restart` starts them again.

## Variables

Routier emits `define`s you can reference with `$` in your rules:

- `$me` / `$me6` - every IPv4 / IPv6 address on the router.
- `$<iface>_address` / `$<iface>_network` (and `*6`) - per-interface host and
  network addresses.
- `$vrf_<name>_interfaces` / `$vrf_<name>_members` - a VRF's master device and
  its member devices. The `vrf_` prefix keeps these from clashing with an
  interface of the same name.
- `$vrf_<name>_address` / `$vrf_<name>_address6` - the addresses on a VRF
  device (`vrfs.<name>.addresses`).
- `$dns_allow_from` / `$dns_allow_from6` - the resolver's client ACL
  (`dns.server.allow_from`), split by family.
- `$dns_listen` / `$dns_listen6` - the addresses the resolver listens on, with
  `iface(...)` / `vips(...)` references already resolved.
- interface-membership sets used by the auto-allow rules.

`GET /api/config/nftables/vars` returns the rendered variable names and
values, and the UI editor autocompletes them when you type `$`.

## Automatic allows

Enabling a feature opens its traffic automatically, with no manual rule
needed:

- WireGuard interfaces with `allow_inbound: true` (their listen port),
- VRRP and conntrackd when configured,
- BGP/OSPF/OSPF6 via their `allow_inbound` interface lists, scoped to those
  interfaces and their subnets (for a VRF member, the VRF device and the
  member's subnets); the BGP list also opens BFD (UDP 3784 and
  3785, plus 4784 for multihop BFD neighbors on that subnet, see
  [routing.md](routing.md#bgp)),
- DNS via `dns.server.allow_inbound`, on the configured `port` (53 by default).
  Unlike the routing protocols, the DNS rule is scoped by the resolver's own
  `allow_from` ACL rather than by the interface subnet, because a resolver's
  clients are routed rather than on-link. Firewall and daemon therefore always
  agree on who may query.
- the Prometheus exporter via `monitoring.exporter.allow_inbound`, on its
  `port` (9469 by default), scoped like the routing protocols.
- each `web.vrf_listeners` entry, on its VRF, address and port, from its
  `allow` prefixes only ([web-tls.md](web-tls.md#listening-in-a-vrf)).

Frames switched inside a bridge are not filtered: Routier keeps them out of
netfilter when `br_netfilter` is loaded (see [interfaces.md](interfaces.md)).

`allow_inbound` lists accept an interface, VLAN, WireGuard or tunnel name. A
name that matches none of those emits no rule and logs a warning rather than
failing the render.

## Defaults and editing

Default rules ship in the package as first-boot config; once you edit the
ruleset, Routier keeps your rules and only re-applies the automatic allows.
The **Firewall** UI edits each chain in its own tab, with a Defines tab
alongside, and keeps in-progress edits across a refresh.
