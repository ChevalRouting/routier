# DNS (BIND)

Routier manages a BIND 9 name server declaratively. One daemon covers both
roles a router needs: a **recursive/forwarding resolver** for its clients, and
an **authoritative server** for local zones. Zones, records, forwarding and
ACLs live in the `dns.server` section of the config; the apply pipeline renders
`named.conf` plus one zone file per zone, validates them, and reloads `named`
over its control channel.

## Overview

The `dns` section has two independent halves:

| Key | Scope |
|-----|-------|
| `dns.nameservers`, `dns.search` | the **router's own** resolver, rendered into `/etc/resolv.conf` |
| `dns.server` | the DNS server the router **runs for its clients** |

They are separate on purpose. `nameservers`/`search` only ever touch
`/etc/resolv.conf` (see [system.md](system.md)); they do not configure BIND, and
they are not upstreams for it. A router that resolves through its own server
points `nameservers` at a loopback or listen address it serves:

```yaml
dns:
  nameservers: [127.0.0.1]
  search: [corp.example]
  server:
    enabled: true
    ...
```

`dns.server` is optional and additive: omit it (or set `enabled: false`) and
nothing under `/etc/bind/` is rendered, the service is stopped and removed from
the boot runlevel, and no firewall rules are emitted.

## Modes

The two roles are independent. `dns.server.mode` selects which of them this
server performs:

| Mode | Recursion for clients | Serves `zones` | Use for |
|------|----------------------|----------------|---------|
| `forwarder` | yes | no | a resolver for the network, no local zones |
| `authoritative` | **no** | yes | an internal zone server only |
| `both` | yes | yes | the common appliance case |

`mode` is optional. When omitted it is inferred: zones with no
`upstreams`/`forward` is `authoritative`, zones alongside them is `both`, and
anything else is `forwarder`. Setting it explicitly is worth doing anyway, it
turns a silent misconfiguration into a validation error, so
`mode: authoritative` with an upstream still configured is rejected rather than
quietly recursing.

The mode is not cosmetic. `forwarder` and `both` render `recursion yes` plus
`allow-recursion { routier_clients; }`; `authoritative` renders `recursion no`,
so a query for anything outside the local zones is answered **REFUSED** and no
root `forwarders` block is emitted. Without that distinction an authoritative
server would still recurse from the root hints for any name outside its zones -
an open resolver for every client in `allow_from`, which is both a wider
service than intended and a DNS amplification risk.

```yaml
dns:
  server:
    enabled: true
    mode: authoritative
    listen: [iface(lan)]
    allow_from: [10.0.0.0/24]
    zones:
      - name: home.arpa
        ...
```

## Forwarding resolver

The minimum viable resolver is a set of listen addresses, an ACL, and
upstreams. This is the full configuration of a site router that forwards one
internal domain and its reverse space to an internal resolver and everything else
to a public one:

```yaml
dns:
  nameservers: [127.0.0.1]
  search: [corp.example]
  server:
    enabled: true
    listen:
      - 127.0.0.1
      - iface(servers)        # 10.0.10.2
      - vips(servers)         # 10.0.10.1  (VRRP VIP)
      - iface(clients)        # 10.0.20.2
      - vips(clients)         # 10.0.20.1  (VRRP VIP)
      - iface(guest)          # 10.0.30.2
      - iface(dum0)           # 10.0.0.53
    allow_from:
      - 10.0.10.0/24
      - 10.0.20.0/22
      - 10.0.30.0/24
      - 127.0.0.1/32
      - 10.0.0.53/32
    allow_inbound: [servers, clients, guest]
    upstreams: [1.1.1.1]
    forward:
      - domain: 10.in-addr.arpa
        servers: [10.0.0.54]
      - domain: corp.example
        servers: [10.0.0.54]
    cache:
      disabled: true
```

Server fields:

| Field | Meaning |
|-------|---------|
| `listen` | addresses to answer on (see below); rendered as `listen-on` / `listen-on-v6` |
| `port` | listen port, 53 by default; the firewall auto-allow follows it |
| `allow_from` | the client ACL, rendered as `acl routier_clients` and used by `allow-query`/`allow-recursion` |
| `allow_inbound` | interfaces on which the firewall accepts DNS (see [Firewall](#firewall)) |
| `upstreams` | root forwarders; omit for full recursion from the root hints |
| `query_source` / `query_source_v6` | source address of upstream queries, rendered as `query-source` / `query-source-v6`; the kernel picks it when unset |
| `forward` | per-domain conditional forwarding |
| `cache` | cache sizing and TTL clamps |
| `dnssec` | enable DNSSEC validation (off by default) |
| `log_queries` | log every query to the named log, for the live query stream |
| `zones` | authoritative zones |
| `views` | split-horizon views |
| `extra` | raw lines appended inside `options` |

`allow_from` is **mandatory** when the server is enabled. BIND would otherwise
apply its own defaults, and an empty ACL means a resolver nobody can use.

`cache.disabled: true` renders `max-cache-ttl 0` and `max-ncache-ttl 0` rather
than a zero-sized cache: every answer becomes non-cacheable while the cache
structures stay allocated, which is the well-behaved way to express "do not
cache" in BIND.

### Listen address references

A `listen` entry is one of:

- a literal IP, `127.0.0.1`, `0.0.0.0`
- `iface(<name>)`, the static host addresses of that interface or VLAN
- `vips(<name>)`, the VRRP virtual addresses associated with that interface

The reference forms exist because interfaces are selected by MAC or by index
(see [interfaces.md](interfaces.md)), so `wan` stays `wan` even when the NIC
becomes `eth2` on the next box. Literal IPs in the DNS config would silently go
stale in exactly the situation the rest of the config is designed to survive.

Resolution is pure, it reads the config, never the live system, so
`routier plan` stays safe to run anywhere. Addresses are sorted and
de-duplicated, and split into `listen-on` / `listen-on-v6` by family. An
interface whose only address is `dhcp` or `slaac` cannot be a listen target
(the address is unknowable at render time) and is rejected by validation; use a
literal or `0.0.0.0` there.

## VRRP virtual addresses

Listening on a VRRP VIP is a normal thing for an HA pair to want: clients point
at the VIP, and whichever node holds it answers. But the VIP does not exist on
the BACKUP node, and BIND binds its `listen-on` addresses when it starts or
reconfigures.

Routier handles this by emitting

```
net.ipv4.ip_nonlocal_bind = 1
net.ipv6.ip_nonlocal_bind = 1
```

into the rendered sysctl whenever any `listen` entry is a `vips(...)` reference
- unless you have already set `net.ipv4.ip_nonlocal_bind` yourself, in which
case your value wins. With it, `named` binds the VIP at startup whether or not
the address is currently present, and no keepalived transition hook is needed.

Note this is a **global** kernel toggle, not a per-socket one; it allows any
process on the box to bind a non-local address. If you would rather not enable
it, the alternative is `listen: [0.0.0.0]` with the firewall restricting who can
reach port 53, at the cost of the per-address precision.

## Authoritative zones

```yaml
dns:
  server:
    enabled: true
    mode: both
    listen: [iface(lan)]
    allow_from: [10.0.0.0/24]
    allow_inbound: [lan]
    upstreams: [1.1.1.1, 9.9.9.9]
    cache: { size: 64m, max_ttl: 3600 }
    zones:
      - name: home.arpa
        ttl: 300
        nameservers: [ns1.home.arpa.]
        soa:
          primary: ns1.home.arpa.
          email: hostmaster@home.arpa
          refresh: 3600
          retry: 600
          expire: 604800
          minimum: 300
        records:
          - { name: "@",   type: A,     value: 10.0.0.1 }
          - { name: ns1,   type: A,     value: 10.0.0.1 }
          - { name: nas,   type: A,     value: 10.0.0.10 }
          - { name: nas,   type: AAAA,  value: "2001:db8::10" }
          - { name: files, type: CNAME, value: nas.home.arpa. }
          - { name: "@",   type: MX,    value: mail.home.arpa., priority: 10 }
          - { name: "@",   type: TXT,   value: "managed by routier" }
      - name: 0.0.10.in-addr.arpa
        nameservers: [ns1.home.arpa.]
        soa: { primary: ns1.home.arpa., email: hostmaster@home.arpa }
        records:
          - { name: "1",  type: PTR, value: gw.home.arpa. }
          - { name: "10", type: PTR, value: nas.home.arpa. }
```

A zone with `primaries` is a secondary zone, transferred in from those addresses;
it cannot also carry local `records`. Otherwise it is a primary zone and renders
a zone file, even when `records` is empty or omitted. Routier still generates SOA
and NS records from the zone metadata. An empty primary zone needs nameservers
and `soa.email`; nameservers inside the zone still need A or AAAA glue records. Supported record types are `A`, `AAAA`, `CNAME`, `MX`, `TXT`, `SRV`,
`PTR`, `NS`, `CAA`, `SSHFP` and `TLSA`; `priority` applies to `MX` and `SRV`
only. `soa.email` is written in either form, `hostmaster@home.arpa` or
`hostmaster.home.arpa.`, and converted to zone-file form on render.

### Nameservers need address records

Every name in `nameservers` that falls **inside** the zone must also have an
`A` or `AAAA` record in that zone. This is not a style preference:
`named-checkzone` treats missing NS glue as an **error**, not a warning, so the
zone would be rejected at apply time. Validation catches it first, with a
message naming the nameserver. A nameserver outside the zone needs no glue and
is accepted as-is.

### Primary and secondary zone transfers

The zone editor offers a Primary/Secondary role selector. Switching to secondary
removes local records from the staged zone: its contents are supplied by the
primary. Enter primary IPs under Primary servers. On the primary, enter the
secondary IPs under Secondary servers. NS records remain independent of these
transfer permissions.

```yaml
# Primary router
zones:
  - name: example.net
    nameservers: [ns1.example.net.]
    soa: { email: hostmaster@example.net }
    records:
      - { name: ns1, type: A, value: 192.0.2.1 }
    secondaries: [192.0.2.2]
    transfer_key:
      name: transfer.example.net
      secret: REPLACE_WITH_BASE64_SECRET

# Secondary router
zones:
  - name: example.net
    primaries: [192.0.2.1]
    transfer_key:
      name: transfer.example.net
      secret: REPLACE_WITH_SAME_BASE64_SECRET
```

Generate a key once in the zone editor, then show and copy its name and secret
to the other router's import fields. Both use HMAC-SHA256. Secrets are masked
by default; removing the key selects IP-only authorization. Keys live in the
configuration and are included in config exports and backups. The rendered
`named.conf` is restricted to root and the named group (0640). A key name reused
across zones must have the same secret.

Secondary zones support `transfer_source` and `transfer_source_v6` to select the
local IPv4 and IPv6 addresses BIND uses for outgoing transfer requests and SOA
refreshes. Primary zones use `notify_source` and `notify_source_v6` for outgoing
notifications instead. The zone editor shows the fields appropriate to the role
and carries the source addresses across when changing roles. Leave them empty
or use `*` for automatic selection. Transfer sources must be authorized by the
primary; notify sources must be recognized by the secondary as its primary or
allowed through `allow-notify`. Transfer-source fields on primary zones are
rejected before apply because BIND does not allow them there.

```yaml
zones:
  - name: example.net
    primaries: [198.51.100.12, "fd00:42::2"]
    transfer_source: 198.51.100.11
    transfer_source_v6: fd00:42::1
```

`secondaries` renders a zone-specific `allow-transfer`, requiring the source IP
and the TSIG key when configured, plus explicit notifications to those peers.
Without configured secondaries, ordinary zones retain the global transfer deny.
Transfers use TCP on the configured DNS port; notifications and SOA checks also
need DNS reachability. Include peer addresses in `allow_from` where SOA queries
need access, and permit the relevant interfaces through `allow_inbound`.
Secondary zone files are stored under `/var/bind`, where named can write them.
This supports ordinary and view-scoped zones. With views, peer queries must match
the intended view. DHCP-generated zones retain their existing update-key transfer
policy; declared DHCP-managed zones can use `secondaries` to override it.

### Automatic serials

If `soa.serial` is set, it is used verbatim and the operator must advance it
when editing the zone. Otherwise pure rendering uses a deterministic content
hash. Under the apply lock, Routier compares the rendered zone with its existing
file while ignoring the serial: unchanged content keeps the existing serial,
and changed content advances it by one with 32-bit wraparound. Initial zones
use the rendered hash. CLI plans and API render diffs use the same read-only
serial preparation against existing files. DHCP-managed zones retain their dynamic serial handling.

### Reverse zones

Reverse zones are ordinary zones whose name is the `in-addr.arpa` /
`ip6.arpa` form. `routier ipcalc reverse <cidr>` computes the zone name for a
prefix (see [tools.md](tools.md)).

An optional `label` names a zone for people. The DNS page's Zones section
lists zones in pages with a search box and an All, Forward or Reverse filter,
showing the label above the zone name; clicking a zone opens its editor, where
the label can be changed. It does not affect BIND.

```yaml
dns:
  server:
    zones:
      - name: 113.0.203.in-addr.arpa
        label: site-a public 203.0.113.0/24
```

### Zones fed by DHCP

When `dhcp.ddns` is enabled, Kea drives a forward zone and the matching reverse
zones through dynamic updates: leases become `A`/`AAAA`/`PTR` records. Routier
creates and owns those zones automatically as dynamic primaries with an
`allow-update` TSIG key, so do not also declare them under `dns.server.zones`.
See [dhcp.md](dhcp.md) for the configuration.

## Views (split-horizon)

`views` answers the same name differently depending on who asks:

```yaml
dns:
  server:
    enabled: true
    listen: [iface(lan), iface(dmz)]
    allow_from: [10.0.0.0/24, 192.0.2.0/24]
    views:
      - name: internal
        match_from: [10.0.0.0/24]
        recursion: true
        upstreams: [1.1.1.1]
        zones:
          - name: corp.example
            nameservers: [ns1.corp.example.]
            soa: { primary: ns1.corp.example., email: hostmaster@corp.example }
            records:
              - { name: "@",  type: A, value: 10.0.0.1 }
              - { name: ns1,  type: A, value: 10.0.0.1 }
              - { name: wiki, type: A, value: 10.0.0.20 }
      - name: external
        match_from: [any]
        recursion: false
        zones:
          - name: corp.example
            nameservers: [ns1.corp.example.]
            soa: { primary: ns1.corp.example., email: hostmaster@corp.example }
            records:
              - { name: "@",  type: A, value: 192.0.2.1 }
              - { name: ns1,  type: A, value: 192.0.2.1 }
```

View fields: `name`, `match_from` (client ACL, `any` when omitted), `recursion`
(overrides the server-level mode for this view), `upstreams`, `forward`,
`zones`, `extra`.

Two BIND rules to know:

- **Views are all-or-nothing.** If any view exists, every zone must live inside
  one; BIND rejects a config that mixes top-level zones with views. With
  view-scoped zones only, as above, Routier renders exactly the views you
  declare. Declaring top-level `zones` alongside `views` switches to
  inheritance, described below.
- **Order matters.** The first view whose `match_from` matches the client wins,
  so put the most specific view first and the catch-all last.

Zone files of view-scoped zones are rendered per zone name, so two views serving
the same zone name need two differently-named zones; a single zone name
rendered twice would collide on its file path. Use inheritance to serve one
zone with different records per client group.

### Views that inherit the top-level zones

When `zones` stay top-level and `views` are declared too, every view inherits
the top-level zones and forward entries. Routier renders a view named
`default` that holds the top-level zones exactly as without views, and serves
every client that matches none of the declared views. A declared view can
change the answers its clients get in two ways:

- `exclude_addresses` drops `A` and `AAAA` records whose address falls in one
  of the listed prefixes.
- `rewrite_addresses` replaces `A` and `AAAA` answers whose address falls in
  `prefix` with `addresses`, for example to send clients that cannot reach an
  internal service address to the public front end of that service.
- `overrides` replaces records: each override record replaces the whole RRset
  of the same name and type in the named top-level zone, and adds it when the
  name has none.

When several of these match, an override wins over any address rule, and among
address rules the longest matching prefix wins: a `rewrite_addresses` prefix
inside an `exclude_addresses` prefix rewrites that range and excludes the rest.

```yaml
dns:
  server:
    enabled: true
    listen: [0.0.0.0, "::"]
    allow_from: [192.168.0.0/24, "2001:db8:1::/64", 10.0.0.0/8]
    upstreams: [1.1.1.1]
    zones:
      - name: example.net
        nameservers: [ns1.example.net.]
        soa: { email: hostmaster@example.net }
        secondaries: [10.0.0.2]
        records:
          - { name: ns1, type: A,    value: 10.0.0.1 }
          - { name: ns1, type: AAAA, value: "fd00:1::1" }
          - { name: api, type: AAAA, value: "fd00:1:23::5" }
    views:
      - name: lan
        match_from: [192.168.0.0/24, "2001:db8:1::/64"]
        exclude_addresses: ["fc00::/7"]
        rewrite_addresses:
          - prefix: "fd00:1:23::/64"
            addresses: ["2001:db8:9::38"]
        overrides:
          - zone: example.net
            records:
              - { name: ns1, type: AAAA, value: "2001:db8:1::1" }
```

Clients in `192.168.0.0/24` get `ns1.example.net` at `2001:db8:1::1`, `api` at
`2001:db8:9::38`, and no other unique local address; everyone else, the
secondary at `10.0.0.2` included, gets the zone as declared.

How it renders:

- An `acl routier_view_<name>` per declared view. The `default` view matches
  `!routier_view_<name>; ... any;`, so it comes first in `named.conf` and still
  only catches the clients left over. BIND requires a zone to be defined before
  another view can share it.
- Every declared view shares the top-level zones, and the zones DHCP updates,
  with `in-view "default"`: one zone in memory, one file, one serial, and
  dynamic updates seen by every view. Transfers and notifications to
  secondaries come from the `default` view only, so the secondaries must not
  match a declared view.
- A view with `exclude_addresses` or `overrides` gets a response policy zone,
  `routier.rpz`, in `/etc/bind/zones/views/<view>/`. Each excluded prefix
  becomes an `rpz-ip` trigger that turns an answer containing such an address
  into an empty answer for that type, and each rewritten prefix an `rpz-ip`
  trigger whose local data are the replacement addresses. BIND applies name
  triggers before address triggers and picks the longest matching address
  trigger, which gives the precedence above. A name with overrides, or with
  an RRset whose addresses fall under different rules (kept, excluded or
  rewritten), becomes a name trigger carrying the name's records with the
  overrides and address rules applied, since an address trigger would replace
  the whole RRset. The policy zone answers no queries itself and is never
  transferred.
- Each declared view inherits the top-level `forward` entries; its own entries
  win for the same domain. `recursion` and `upstreams` work as in any view.

Response policies apply to recursive queries, which is what stub resolvers and
forwarders send. A query with recursion disabled (`dig +norec`) gets the zone
as declared. The rewrites are computed from the configured records: a name
trigger replaces every record of that name, so records added to the same name
by DHCP updates are hidden in that view, while `rpz-ip` triggers, excluded and
rewritten prefixes alike, also catch dynamic and recursive answers.

Rules checked by validation:

- A declared view needs an explicit `match_from` without `any`, and a name made
  of letters, digits, `-` and `_`. `default` is reserved.
- A view with `exclude_addresses` or `overrides` must recurse.
- `overrides` name a top-level primary zone. A view may still declare zones of
  its own, as long as they are not top-level zones.
- `rewrite_addresses` replacements are in the family of their prefix and lie
  outside every excluded or rewritten prefix of the view. A prefix appears
  once across `exclude_addresses` and `rewrite_addresses`, and none covers a
  whole address family.
- An override record cannot fall inside an excluded or rewritten prefix, and
  a rewritten name cannot end up with a `CNAME` beside other records.

The zones API and the routier OpenTofu provider keep editing the top-level
zones; the views follow on the next apply. Once views exist BIND resolves
`rndc` zone commands per view, so apply, `routier dns reload <zone>`, the zone
reload API and DHCP zone merges name the `default` view, and the policy zone
is reloaded in its own view. Inheritance also works in a VRF resolver,
including one with `mirror_zones`.

## Private and internal domains

BIND ships defaults built for a public recursive resolver, and two of them
break an internal, unsigned domain. For every `forward[].domain` and every
`zones[].name` that does not set `dnssec: true`, Routier emits the countermeasure:

```
validate-except {
    "10.in-addr.arpa";
    "corp.example";
};
disable-empty-zone "10.in-addr.arpa";
```

Each addresses a different failure:

1. **`validate-except`, SERVFAIL from DNSSEC validation.** When validation is
   on, an internal server serving an unsigned zone under a signed parent yields
   a bogus answer, and bogus answers are returned as SERVFAIL rather than as
   data. `validate-except` marks the domain as an island of trust.
   `validate-except` takes a **list**; BIND rejects repeated statements, so all
   exempt domains are emitted in one block.
2. **`disable-empty-zone`, NXDOMAIN from a built-in empty zone.** With
   `empty-zones-enable` (BIND's default), BIND serves empty zones for the
   RFC 1918 reverse spaces, `home.arpa`, `resolver.arpa`, `service.arpa` and a
   long tail of others. A built-in empty zone **shadows** a `forward` or
   `primary` zone of the same name: the query never reaches your server and
   every lookup returns NXDOMAIN with no upstream traffic on the wire.

`disable-empty-zone` is emitted only for names that actually have a built-in
empty zone, the `in-addr.arpa`, `ip6.arpa`, `home.arpa`, `resolver.arpa`,
`service.arpa` and `empty.arpa` families. Emitting it for an ordinary domain
like `corp.example` would be a no-op that BIND warns about on every apply, so it
is left out.

Note that `home.arpa`, the conventional choice for an internal zone, and the
example above, **is** on the empty-zone list. An internal `home.arpa` without
`disable-empty-zone` silently returns NXDOMAIN for everything.

Set `dnssec: true` on a `forward` or `zones` entry when that domain is genuinely
DNSSEC-signed and you want it validated. Routier then omits it from
`validate-except`. Setting it on an unsigned internal domain reintroduces
failure mode 1 in full.

`dns.server.dnssec` (the server-level flag) controls whether validation runs at
all, `dnssec-validation auto` when set, `no` when not. It is off by default.

## Resolvers in VRFs

`dns.server.vrfs` maps an existing VRF name to a resolver of its own. Each
entry takes the same fields as `dns.server`: `enabled`, `listen`, `allow_from`,
`upstreams`, `forward`, `zones` and `views`. Nested `vrfs` are rejected.

Each enabled instance runs BIND through `ip vrf exec`, so its sockets and
upstream traffic belong to that VRF. Its configuration, primary zone files,
secondary copies, cache, logs and runtime files are kept apart under
`/etc/bind/vrfs/<name>/`, which lets instances in different VRFs use the same
listen addresses and zone names. Listen addresses must belong to interfaces in
the named VRF.

Apply validates each configuration with `named-checkconf -z`, starts missing
instances and reloads running ones with SIGHUP. Removing or disabling an entry
stops its process, and reapplying restarts any that are missing. The main
resolver keeps its own service and control channel. VRF instances have no
rndc listener, so inspect them through their configuration and logs. Primary
zone serials advance automatically in their zone files too.

Set `mirror_zones: true` on a VRF entry to serve the zones of the main resolver
there as well, without copying them into the entry. Primary zones are served
from the same records and notify `mirror_secondaries`; secondary zones are
transferred from `mirror_primaries`, because the main resolver's primaries are
not reachable from inside the VRF. `mirror_source` sets the notify and transfer
source address, which must belong to the VRF. A zone listed in the entry itself
replaces the mirrored zone of the same name.

```yaml
dns:
  server:
    vrfs:
      services:
        enabled: true
        listen: [198.51.100.53, 198.51.100.1]
        allow_from: [198.51.100.0/24]
        mirror_zones: true
        mirror_primaries: [198.51.100.2]
        mirror_source: 198.51.100.1
```

`query_source` and `query_source_v6` pin the source address of the queries an
instance sends to its upstreams. Without them the kernel picks the source, which
can be a loopback address that the Internet NAT does not masquerade, so every
recursive lookup fails. Set them to a service address of the VRF, typically an
anycast address that is also in `listen` and that the NAT covers. Each must be
an address of the matching family. VRF entries do not inherit these fields, or
`upstreams`, from `dns.server`.

```yaml
dns:
  server:
    vrfs:
      services:
        enabled: true
        listen: [192.0.2.53, "2001:db8::53"]
        allow_from: [192.0.2.0/24, "2001:db8::/48"]
        upstreams: [198.51.100.1]
        query_source: 192.0.2.53
        query_source_v6: "2001:db8::53"
```

Use `allow_inbound` with interfaces of the VRF to open DNS in the generated
firewall, or write explicit rules. Clients are allowed by `allow_from`. An
instance does not import routes or allow traffic between VRFs: its upstreams
must be reachable from the VRF, including through any route leak configured
for Internet access.

The host needs Linux VRF process support (`ip vrf exec` and its cgroup
support). An instance that fails to start fails the apply. Each instance uses
one worker thread unless `threads` is set. DHCP dynamic updates stay on the
main resolver.

Friend hello reports `dns_vrf: true`, so fleet controllers can refuse to stage
these settings on routers that do not support them.

## How Routier talks to named

BIND is driven over its **rndc control channel** on `127.0.0.1:953`, keyed by
`/etc/bind/rndc.key`. The key is generated with `rndc-confgen` on first apply if
it does not already exist, and is owned by `named` with mode `0640`. Unlike
Kea's unix control socket, this is a loopback TCP port; it is bound to
`127.0.0.1` and its `allow` list is `127.0.0.1` only.

Validation happens in two places, for a reason:

- **Zone files, before they are written**, with `named-checkzone <origin>
  <file>`. Zone files are self-contained, so they validate in a staging
  directory and a bad zone aborts the apply before anything reaches disk.
- **`named.conf`, after it is written**, with `named-checkconf`. The config
  references its zone files by absolute path, so it can only be validated once
  those files exist, the same reason Kea's config is validated in place. A
  non-zero exit aborts the apply and the snapshot rollback fires.

Both gates key off the **exit code**. Both tools emit warnings on healthy input
(zone hygiene notes, unused-`nodefault` notices), and a warning must not fail an
apply.

Reload is as narrow as the change allows:

1. Only zone data changed → `rndc reload <zone>` for each changed zone. Nothing
   else is touched, and no cache is dropped. Because each zone is its own render
   artifact, a one-record edit reloads exactly one zone.
2. `named.conf` changed → `rndc reconfig`, which loads new and changed zones
   without disturbing the rest.
3. `rndc` unreachable → `rc-service named reload`, then `restart` as a last
   resort.
4. `named` not running → `rc-service named start`.

Zone files for zones that have left the config are removed on apply, so a
deleted zone does not linger on disk.

Ordering: `named` is reloaded **before** Kea, so the resolver is answering
before DHCP starts handing its address out to clients. See
[architecture.md](architecture.md).

## Firewall

In DNS settings, **Disable automatic DNS firewall rules** sits beside
**Open the firewall on**. Enabling it hides the interface selector and suppresses
only automatic DNS allow rules. Existing interface selections are retained, so
turning it off restores them. BIND listen addresses and client access settings
continue to apply. Other services keep their automatic firewall rules.

```yaml
dns:
  server:
    disable_auto_rules: true
```

With automatic DNS rules enabled, DNS is opt-in per interface through `allow_inbound`:

```yaml
dns:
  server:
    allow_inbound: [lan, servers]
```

which emits, for each listed interface and each address family present in
`allow_from`:

```
iifname $lan_interfaces ip saddr $dns_allow_from meta l4proto { tcp, udp } th dport 53 accept comment "routier: dns"
```

The rule uses the configured `port`, so a non-default `dns.server.port` is
followed automatically. Unlike the BGP and OSPF auto-allows, the DNS rule is
scoped by the resolver's own `allow_from` ACL rather than by the interface's
subnet: a resolver's clients are routed, not necessarily on-link, so subnet
scoping would drop legitimate queries. Firewall and daemon therefore always
agree on who may query.

`allow_inbound` accepts an interface, VLAN, WireGuard or tunnel name. A name
matching none of those emits no rule and logs a warning rather than failing the
render.

Two variables are exported for use in your own rules:

- `$dns_allow_from` / `$dns_allow_from6`, the client ACL, split by family.
- `$dns_listen` / `$dns_listen6`, the resolved listen addresses.

See [firewall.md](firewall.md).

## Runtime operations

| Endpoint | Purpose |
|----------|---------|
| `GET /api/dns` | mode, recursion, port, listen addresses, upstreams, zones |
| `GET /api/dns/stats` | service state plus key BIND counters |
| `GET /api/dns/zones` | declared records with the live serial per zone |
| `GET /api/dns/zones/{name}` | one zone |
| `POST /api/dns/zones/{name}/reload` | `rndc reload <zone>` |
| `POST /api/dns/cache/flush` | flush the cache, or one name |
| `POST /api/dns/query` | resolve a name through the local resolver |
| `GET /api/dns/queries/stream` | live query log (needs `log_queries: true`) |

`GET /api/dns/stats` returns 200 with `running: false` when `named` is not
running, rather than an error, so the UI can show "stopped" instead of a failure.

The same operations exist on the CLI:

```
routier dns                       overview (mode, listen, zones, state)
routier dns stats                 key statistics
routier dns zones [name]          declared records, serial, live-answer check
routier dns query <name> [type]   resolve through the local resolver
routier dns flush [name]          flush the cache or one name
routier dns reload [zone]         reconfigure, or reload one zone
```

Zone views report both what the config **declares** and whether the running
server actually **answers** for the zone, with its live SOA serial. A zone that
is declared but unanswered is the signature of a zone that failed to load, and
is worth checking against the named log.

## Migrating from VyOS `service dns forwarding`

| VyOS | Routier |
|------|---------|
| `listen-address <ip>` | `dns.server.listen`, prefer `iface(...)` / `vips(...)` |
| `allow-from <cidr>` | `dns.server.allow_from` |
| `name-server <ip>` | `dns.server.upstreams` |
| `domain <d> { name-server <ip> }` | `dns.server.forward[]` |
| `cache-size 0` | `dns.server.cache.disabled: true` |
| `cache-size <n>` | `dns.server.cache.size` |
| `negative-ttl <n>` | `dns.server.cache.max_negative_ttl` |
| `dnssec <mode>` | `dns.server.dnssec` (plus per-domain `dnssec: true`) |
| `ignore-hosts-file` | no key needed, BIND never reads `/etc/hosts` |
| `no-serve-rfc1918` | inverted: Routier emits `disable-empty-zone` for the RFC 1918 reverse spaces you actually forward or serve |
| `port <n>` | `dns.server.port` |
| `system` | set `dns.server.upstreams` explicitly |
|, | `dns.server.zones` has no VyOS equivalent; VyOS forwards only |

## Not supported

- **DNSSEC signing of local zones.** The schema accepts `dnssec: true` on a zone
  and renders `dnssec-policy default` with `inline-signing`, but Alpine's `bind`
  and `bind-tools` packages do not ship `dnssec-keygen`/`dnssec-signzone`, so key
  management is not yet wired up. Treat signing as untested.
- **Zone transfers out.** `allow-transfer { none; }` is rendered
  unconditionally; Routier does not model secondaries of its own zones. BIND is
  capable of it, so this is a schema gap rather than a daemon limitation.
- **Dynamic UPDATE.** `allow-update { none; }` is rendered unconditionally.
  Routier owns the zone files, and an out-of-band update would be overwritten on
  the next apply.
- **Response policy zones / blocklists.** Not modelled.
- **DNS statistics history.** Statistics are live only; they are not recorded
  into the stats database the way interface and BGP metrics are.
