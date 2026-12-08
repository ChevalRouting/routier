# Monitoring

Routier collects metrics and exposes live status. In the UI, the
**Monitoring** sidebar group has two pages: **System** (resources, processes,
logs) and **Network** (topology, traffic, flows, BGP, neighbors, probes). The
dashboard summarizes the same data.

## Stats

A background collector records interface, system, BGP, protocol, neighbor,
LLDP/CDP, and route metrics into the local SQLite database.

- `GET /api/stats` - current snapshot.
- `GET /api/stats/history` - time series (used by the dashboard traffic
  charts).
- `GET /api/stats/neighbors`, `GET /api/stats/lldp`, `GET /api/stats/processes`.
- CLI: `routier collect-stats --db ... --config ...` (run periodically).

Collection intervals are configurable, in seconds:

```yaml
monitoring:
  collection:
    iface: 5
    system: 10
    bgp: 30
    proto: 30
    neighbors: 30
    lldp: 300
    routes: 60
```

Stats history is kept for 30 days. The `routier-ui` daemon prunes older rows
hourly, and a crontab entry (`routier prune-stats`) does the same so cleanup
still runs when the UI is stopped. The database uses SQLite incremental
auto-vacuum, so space freed by pruning is returned to the filesystem.

## Live traffic

**Monitoring > Network > Live Traffic** shows the throughput of one interface
as it happens, in the manner of `nload`. Incoming and outgoing traffic each get
a bar graph of the last 60 seconds, with the current, average, minimum and
maximum rate over that window, the current packet rate, and the total bytes
the kernel has counted since the interface was created.

`GET /api/stats/live?iface=<name>` streams one sample per second as server-sent
events. Each sample carries the byte and packet rates computed from the
interface counters in `/sys/class/net/<name>/statistics`, the counter totals,
and the operational state. Nothing is recorded into the stats database.

## Connectivity probes

Scheduled ICMP checks record reachability and average round-trip time for a
target. Configure them under **Monitoring > Network > Probes**; the dashboard shows their
latest status and history read-only.

```yaml
monitoring:
  probes:
    - name: uplink
      target: 1.1.1.1
      interval: 300
      timeout: 5000
```

`interval` is in seconds and `timeout` in milliseconds. Probe samples are
recorded into the stats database and served by `GET /api/stats/history` under
the `probes` series.

## Link-layer discovery (LLDP/CDP)

Routier can run the `lldpd` daemon to discover directly connected switches and
routers over LLDP (802.1AB) and Cisco's CDP. Each neighbor reports the local
interface, remote chassis name and management IP, remote port, and VLAN. The
**Monitoring > Network > Neighbors** section shows these alongside the ARP/NDP tables, and
`GET /api/routing/lldp` returns the live view.

Discovery is off by default and enabled per configuration:

```yaml
monitoring:
  lldp:
    enabled: true
    cdp: true
    transmit: false
    interfaces:
      - eth1
      - eth2
```

- `cdp` also receives (and, with `transmit`, sends) CDP frames in addition to
  LLDP.
- `transmit` advertises this router to its neighbors. When false, `lldpd` runs
  in receive-only mode and sends nothing. When enabled, the router advertises a
  system description of `Routier` and uses its configured hostname as the
  system name, rather than the default kernel `Linux` values.
- `interfaces` restricts discovery to the listed interfaces. When omitted,
  `lldpd` runs on all interfaces.

Discovered neighbors are also recorded into the stats database on the `lldp`
collection interval and served by `GET /api/stats/lldp`.

## Traffic flows (sFlow)

Routier samples forwarded and incoming packets, exports them as sFlow v5 to
any number of collectors, such as an [akvorado](https://github.com/akvorado/akvorado)
inlet, and keeps a bounded history of the resulting flows in the local SQLite
database. **Monitoring > Network > Flows** draws that history as a Sankey
diagram (source, service and destination, or the interfaces traffic crosses)
and lists top talkers, services and per-interface traffic.

Flow sampling is off by default:

```yaml
monitoring:
  flows:
    enabled: true
    sampling: 1000
    interfaces: [wan, lan]
    source: 192.0.2.1
    collectors:
      - address: 198.51.100.10
        port: 6343
    retention:
      hours: 72
      max_flows: 200000
```

- `sampling` samples one packet in N (default 1000). Lower values are more
  accurate and cost more CPU. Each sample carries the rate, so collectors scale
  bytes and packets back up.
- `interfaces` lists configured interfaces whose traffic is sampled, in both
  directions. A packet crossing two sampled interfaces is sampled once, on the
  way in. When omitted, every configured interface and WireGuard tunnel is
  sampled. Interfaces of watched flows (see below) are added to the list.
- `source` is the address datagrams are sent from and announced as the sFlow
  agent. When omitted, the kernel picks the address of the route towards each
  collector.
- `collectors` receive the sFlow datagrams over UDP (default port 6343). The
  list can be empty to keep flows only locally.
- `retention` bounds the local history: flows older than `hours` (default 72)
  are deleted, and only the newest `max_flows` (default 200000) are kept.

Sampling is a set of managed nftables rules in their own `routier_flows`
table: packets entering a sampled interface (forward and input), packets
leaving one that did not enter through another sampled interface (forward),
and the router's own packets leaving one (output). Each rule logs
one packet in N, before the filter chains, to netlink group 6343; the
`routier-ui` daemon reads those packets, sends each sample as an sFlow flow
sample with the input and output interface indexes, and sends interface counter
samples every 20 seconds. It also groups samples into flows by
interface, protocol, addresses and ports, closing a flow after 15 seconds
without packets or 60 seconds after it started, and stores each flow with its
estimated bytes and packets.

The API:

- `GET /api/flows/status` - agent state, sampling, collectors and counters.
- `GET /api/flows?minutes=60&address=192.0.2.10` - recent flows.
- `GET /api/flows/top?dimension=src&minutes=60` - totals by `src`, `dst`,
  `service`, `protocol`, `in_if`, `out_if` or `conversation`.
- `GET /api/flows/series?minutes=60` - bytes per input interface over time.
- `GET /api/flows/sankey?dimensions=src,service,dst&minutes=60` - the largest
  paths across two or three of the `top` dimensions, except `conversation`,
  with the total bytes of the window.
- `GET /api/flows/metadata` - this router's interfaces for akvorado.

### Sending flows to akvorado

Add the akvorado inlet as a collector; its default configuration already
listens for sFlow on UDP 6343. Akvorado drops flows from interfaces it cannot
name, so let it read interface names and speeds from Routier: create an API
key in Routier and add a static provider source to the outlet configuration
(`outlet.yaml` in the docker setup, without the `outlet:` level):

```yaml
outlet:
  metadata:
    providers:
      - type: static
        exporter-sources:
          routier-rt1:
            url: https://rt1.example.net/api/flows/metadata
            headers:
              Authorization: Bearer rtr_api_...
            interval: 10m
            transform: .result.exporters[]
```

The metadata lists the router once per address it sends sFlow from, with
every kernel interface index, the device name, the Routier interface name as
the description, and the link speed in Mbps.

## Traffic reports

Routier turns the flow history into daily, weekly and monthly reports and can
mail them. A report covers one complete period and lists the total traffic,
the 5-minute peak, the IPv4 and IPv6 split, the top speakers, the traffic per
interface and per interface pair, the busiest services, and every watched
flow. **Monitoring > Network > Reports** lists the stored reports, shows one
in detail, previews the email, and resends it.

```yaml
monitoring:
  reports:
    daily: true
    weekly: true
    monthly: true
    hour: 7
    top: 10
    watches:
      - name: Internet uplink
        interface: wan
        percentile: 95
        limit_mbps: 1000
        thresholds: [70, 90, 100]
      - name: Office to datacenter
        interface: lan
        peer: tunnel1
```

- `daily`, `weekly` and `monthly` turn each report on. A report is built at
  `hour` (router time, default 7) once its period is over: yesterday, the
  previous Monday to Sunday, or the previous month.
- `top` is the number of rows in each table (default 10, at most 50).
- `watches` follow one interface, or the traffic between two interfaces
  (`peer`), in both directions. A watch on one interface is measured with the
  interface counters, so it is exact; a watch on a pair uses the sampled
  flows, so flow sampling must be on.
- `percentile` is the percentile used for the link (default 95). Burstable
  offers bill a percentile of the 5-minute rates of the month: with 95, the
  busiest 5% of samples are dropped and the next one is the billed rate, the
  higher of the inbound and outbound value. Reports and the live Network page
  show it for every watch.
- `limit_mbps` is the commitment of the link at that percentile.
- `thresholds` are preventive alerts, in percent of `limit_mbps` (default
  100). When the month-to-date percentile reaches a threshold, Routier
  mails once for that threshold and month.

Rollups keep the reports small: hourly totals per interface pair, family,
speaker and service, and 5-minute byte counts per watch, kept for 400 days.
Raw flows keep their own `retention`. Reports are stored as they were built,
so a resent report matches the original.

## Notifications

Routier sends reports and alerts over SMTP:

```yaml
notifications:
  base_url: https://rt1.example.net
  mail:
    host: smtp.example.net
    port: 587
    security: starttls
    username: routier@example.net
    password: secret
    from: routier@example.net
    name: rt1
    recipients: [noc@example.net]
  alerts:
    bgp: true
    rollback: true
```

- `security` is `starttls` (default, port 587), `tls` (port 465) or `none`.
  The password is redacted from the API and the web UI like other secrets.
- `name` is the sender's display name, the hostname by default. Every subject
  starts with the hostname in brackets.
- `base_url` is used for the links in mails. It defaults to the web UI on
  port 8080: `https://` and the first ACME domain when `web.tls` is set,
  otherwise `http://` and the hostname.
- `alerts.bgp` mails when a BGP session, in any VRF, stays out of the
  Established state for more than 5 minutes, and again when it comes back.
- `alerts.rollback` mails when an apply is rolled back because it was not
  confirmed in time.

Mails go through an outbox in the local database. Failed deliveries are
retried after 1, 5, 30 and 120 minutes, at most 60 mails leave per hour, and
the delivery state of each report shows in the Reports page.

The API:

- `GET /api/reports?period=daily` - stored reports and their delivery state.
- `GET /api/reports/{id}` - one report with its deliveries.
- `GET /api/reports/{id}/email` - the report as the HTML email.
- `POST /api/reports/{id}/send` - mail it again, optionally to `{"to": [...]}`.
- `POST /api/reports/generate` - build the last complete `{"period": "daily"}`
  report now, and mail it with `"send": true`.
- `GET /api/reports/watches` - live state of the watched flows: month-to-date
  percentile, thresholds, current rate and the last 24 hours.
- `POST /api/notifications/test` - send a test mail now and return the SMTP
  error if it fails.

## Prometheus exporter

`routier-ui` can serve the router's metrics at `/metrics` in the Prometheus
text format, for Prometheus, Grafana Alloy or any compatible scraper. It reads
the same values as the UI and adds no daemon:

```yaml
monitoring:
  exporter:
    enabled: true
    listen: [10.0.0.1]
    port: 9469
    allow_inbound: [lan]
```

- `listen` holds the IP addresses to serve on, `127.0.0.1` and `::1` when
  omitted, so the metrics stay local until you choose an address.
- `port` defaults to 9469.
- `allow_inbound` opens the port in the firewall on those interfaces, for
  scrapers on their subnets (see [firewall.md](firewall.md#automatic-allows)).

The exporter follows the configuration within 10 seconds, without an apply of
the network. There is no authentication: expose it only to trusted networks.

| Metric | Type | Labels | Value |
| --- | --- | --- | --- |
| `routier_build_info` | gauge | `version` | always 1 |
| `routier_interface_up` | gauge | `device`, `interface` | 1 when the operational state is up |
| `routier_interface_receive_bytes_total`, `routier_interface_transmit_bytes_total` | counter | `device`, `interface` | bytes |
| `routier_interface_receive_packets_total`, `routier_interface_transmit_packets_total` | counter | `device`, `interface` | packets |
| `routier_interface_receive_errors_total`, `routier_interface_transmit_errors_total` | counter | `device`, `interface` | errors |
| `routier_interface_receive_drops_total`, `routier_interface_transmit_drops_total` | counter | `device`, `interface` | dropped packets |
| `routier_cpu_usage_ratio` | gauge | | CPU busy time, 0 to 1 |
| `routier_memory_total_bytes`, `routier_memory_used_bytes`, `routier_memory_buffers_bytes`, `routier_memory_cached_bytes` | gauge | | memory |
| `routier_swap_total_bytes`, `routier_swap_used_bytes` | gauge | | swap |
| `routier_load1`, `routier_load5`, `routier_load15` | gauge | | load average |
| `routier_uptime_seconds` | gauge | | time since boot |
| `routier_processes` | gauge | | number of processes |
| `routier_conntrack_entries`, `routier_conntrack_entries_max` | gauge | | connection tracking entries and table size |
| `routier_bgp_peer_up` | gauge | `peer`, `asn` | 1 when the session is established |
| `routier_bgp_peer_uptime_seconds` | gauge | `peer`, `asn` | time since the session was established, established sessions only |
| `routier_bgp_peer_prefixes_received` | gauge | `peer`, `asn` | prefixes received |
| `routier_bgp_peer_messages_received_total`, `routier_bgp_peer_messages_sent_total` | counter | `peer`, `asn` | BGP messages |
| `routier_ospf_neighbor_full` | gauge | `neighbor`, `interface`, `area` | 1 when the adjacency is full |
| `routier_probe_up` | gauge | `probe`, `target` | 1 when the last probe got a reply |
| `routier_probe_rtt_seconds` | gauge | `probe`, `target` | average round-trip time of the last probe, when it got a reply |
| `routier_probe_timestamp_seconds` | gauge | `probe`, `target` | Unix time of the last probe |

`device` is the kernel name and `interface` the Routier interface name, empty
for devices the configuration does not name. Every kernel interface is listed,
loopback included. System, BGP and OSPF values are sampled every 5 seconds,
interface and conntrack counters are read at each scrape, and probes report
their last result from the past hour.

## Routing state

- `GET /api/routing/learned` - learned routes (FRR).
- `GET /api/routing/routes` - kernel routes.
- `GET /api/routing/neighbors` - L2/L3 neighbors (ARP/NDP).
- `GET /api/routing/lldp` - LLDP/CDP link-layer neighbors.
- `GET /api/routing/evpn/arp-cache?vni=<n>` - zebra's EVPN neighbor cache of a VNI.
- The **Topology** view (`/topology`) visualizes the routing/interface graph.

### EVPN neighbor cache

`GET /api/routing/evpn/arp-cache?vni=<n>` returns the ARP/ND entries zebra holds
for one VNI, as `vtysh -c "show evpn arp-cache vni <n> json"` reports them. Remote
entries can be `inactive` and live only in zebra, so they never appear in
`/api/routing/neighbors`, which reads the kernel table. It takes the same bearer
token as the other routing reads, and read-only keys may use it.

`vni` must be an integer from 1 to 16777215, otherwise the answer is `400`. A VNI
that zebra does not know, or that has no neighbors, answers an empty `entries`
list; a failing `vtysh` answers `502`. Entries are sorted by address, IPv4 first.

```json
{
  "result": {
    "vni": 100,
    "entries": [
      {"ip": "10.20.0.1", "type": "local", "state": "active", "mac": "aa:bb:cc:00:00:01",
       "local_seq": 0, "remote_seq": 0, "default_gateway": true},
      {"ip": "10.20.0.13", "type": "remote", "state": "inactive", "mac": "52:54:00:12:34:57",
       "vtep": "192.0.2.3", "local_seq": 0, "remote_seq": 1}
    ]
  }
}
```

- `type` is `local` or `remote`, `state` is `active` or `inactive`.
- `vtep` is the remote VTEP address. A remote entry behind a multihomed
  Ethernet segment carries `es` (the ESI) instead.
- `local_seq` and `remote_seq` are the MAC mobility sequence numbers.
- `default_gateway` and `duplicate` appear only when true (gateway MAC/IP,
  duplicate address detection).

## HA status

`GET /api/ha/status` returns VRRP instance roles (MASTER/BACKUP, peers) and
conntrackd state.

## DNS

When a local DNS server is configured (see [dns.md](dns.md)), the **DNS** page
exposes the resolver's live state:

- `GET /api/dns` - resolver state (running, listen addresses, upstreams),
  forward zones, and the authoritative zones with their per-zone serial and
  record count.
- `GET /api/dns/stats` - key statistics: queries, cache hit ratio, SERVFAIL
  rate, request-list depth.
- `GET /api/dns/queries/stream` - live query log (requires
  `dns.server.log_queries`).

All of it is read live from the daemon's control socket; unlike interface and
routing metrics, DNS statistics are not recorded into the stats database, so
there is no DNS history.

## Logs

- `GET /api/logs/stream` - live log stream.
- UI: **Monitoring > System > Logs**.

## Interface and bond status

Under **Monitor → System**, click an interface in the Network Interfaces stats
table to open its live status in a modal. Close it to select another interface
from the stats table. The modal shows kernel link state, flags,
MTU, master/parent relationships, counters, and type-specific attributes such
as VLAN IDs, bridge settings, and tunnel parameters. It uses the equivalent of
`ip -j -d -s link show dev <name>` and includes raw link details. All interface
types in the stats table are supported. Details refresh every five seconds
while open; a failed refresh displays an error alongside the last snapshot.

Bond interface details also show member link failures and LACP aggregator and churn state from
`/proc/net/bonding`. A bond is degraded if a member link is down, LACP churn is
reported, or a member is outside the active aggregator. Historical failure
counts alone do not mark a currently healthy bond as degraded.

`GET /api/system/interfaces/{name}` returns link and optional bond details.
`GET /api/system/bonds` returns all bond status through the authenticated
API. Systems without bonding information return no bonds.

## Live DNS queries

Open the DNS page's query view after enabling query logging in Resolver
settings. The view retains up to 500 queries and supports filtering, expanding
query details, pausing, and clearing the table. The first connection reads the
last 50 named log lines, then follows the log across rotation. Resuming and
reconnecting follow new lines only; queries during a disconnection are not
backfilled. Connection errors are displayed and retried every three seconds.

`GET /api/dns/queries/stream` emits parsed queries as server-sent events. Pass
`history=0` to skip the initial log lines. Comment frames establish the
connection immediately and provide a heartbeat every 15 seconds.
