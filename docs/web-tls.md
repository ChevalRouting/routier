# Web UI certificate and listeners

`routier-ui` serves HTTPS with one of three certificates, chosen under `web.tls`
in the config and applied like any other section. Certificates and private keys
are never part of the config: they stay as files under `/var/lib/routier`, and
the config only names them.

| Source | Config | Files |
|--------|--------|-------|
| Self-signed (default) | no `web.tls` | `/var/lib/routier/tls.crt`, `tls.key` |
| Certificate files | `cert_file`, `key_file` | `/var/lib/routier/tls/<name>` |
| ACME | `acme` | issued into `/var/lib/routier/acme/<directory hash>/` |

The self-signed certificate is created by the package install, or by
`routier-ui` when it is missing. It stays the fallback: an ACME domain that is
not issued yet, a failed issuance, or a name that is not an ACME domain (for
example the router's IP address) is served the fallback certificate. With
`cert_file` and `key_file`, those files are the fallback instead.

`routier-ui` follows the applied config (`/var/lib/routier/last-applied.yml`),
so a change takes effect after `routier apply`, an apply from the UI, or a
rollback, without restarting the service. Replacing a certificate file under
the same name is picked up on the next connection.

## Certificate files

```yaml
web:
  tls:
    cert_file: router.crt
    key_file: router.key
```

Both names are plain file names in `/var/lib/routier/tls`. Paste the PEM
certificate chain and private key under System > Certificates (Custom), or copy
the files there. Pasted PEMs are stored under new names, so the served
certificate changes only on apply. Keys are stored with mode `0600`.

## ACME

```yaml
web:
  tls:
    acme:
      domains: [rt1.example.net]
      email: ops@example.net
```

| Field | Default | Meaning |
|-------|---------|---------|
| `domains` | required | names to request; each must resolve to this router |
| `email` | none | contact address sent to the ACME server |
| `directory` | Let's Encrypt | ACME directory URL of another CA, such as a private step-ca |
| `ca_pem` | system CAs | PEM bundle that the ACME server's HTTPS certificate chains to, for a private CA |
| `eab_kid`, `eab_key` | none | external account binding, for CAs that require one; `eab_key` is base64url |
| `http_port` | `80` | port of the HTTP-01 challenge listener |
| `vrf` | none | VRF the CA lives in: the ACME client connects from inside it, and a second challenge listener bound to it answers the CA's HTTP-01 checks next to the default one |
| `sources` | kernel choice | addresses the ACME client binds in `vrf`, one per family; use addresses only this router announces, never an anycast, so the CA's replies come back here |

Validation uses HTTP-01 only: the CA connects to port 80 of each domain and
`routier-ui` answers on `http_port` with the challenge token. The listener
answers nothing else and does not redirect to the UI. Use `http_port` when port
80 is forwarded to another port. Routier does not open the port: accept it in
the firewall input chain on the interfaces the CA reaches.

Certificates are renewed automatically about 30 days before they expire. A
failed issuance is retried every 15 minutes, and so is a challenge listener
whose port is in use. The ACME account key and the issued certificates are kept
in the cache directory, one per ACME directory, so switching CAs does not reuse
an account.

Routers in an HA pair should each request their own hostname: a name that
follows the VIP is validated on whichever router holds it.

## Listening in a VRF

`routier-ui` listens on `--addr` (`:8080` by default) in the default VRF only.
With `net.ipv4.tcp_l3mdev_accept` left at 0, that listener is unreachable from
hosts routed through a VRF. `web.vrf_listeners` adds listeners inside VRFs,
each on one local address and reachable only from the listed sources:

```yaml
vrfs:
  infra:
    table: 1020
interfaces:
  api-core:
    type: dummy
    vrf: infra
    addresses: [192.0.2.10/32]
web:
  vrf_listeners:
    - vrf: infra
      address: 192.0.2.10
      port: 8080
      allow: [198.51.100.11/32, 198.51.100.12/32, 198.51.100.13/32]
```

| Field | Meaning |
|-------|---------|
| `vrf` | a VRF declared under `vrfs` |
| `address` | unicast IPv4 or IPv6 address declared in `addresses` of an interface in that VRF, usually a dummy ([interfaces.md](interfaces.md#addresses-in-a-vrf)) |
| `port` | TCP port, 1 to 65535; it may equal the main listener's port |
| `allow` | source prefixes (CIDR, same family as `address`) allowed to connect |

Each listener is bound to the VRF device (`SO_BINDTODEVICE`, the device is
named after the VRF) and serves the same API, UI and certificate as the main
listener: HTTPS when the main listener uses TLS, plain HTTP otherwise. A
`(vrf, address, port)` triple may appear only once.

`routier-ui` follows the applied config like `web.tls`: listeners are opened,
closed or updated within a few seconds of `routier apply`, an apply from the
UI, or a rollback, without restarting the service or touching the main
listener. A listener that cannot bind (the VRF or address is not up yet, or
the port is taken) is logged as an error and retried every 5 seconds; the main
listener keeps serving. Sharing a port with the main listener relies on
`tcp_l3mdev_accept` being 0, which keeps sockets in different VRFs apart.

Routier renders one input-chain rule per listener that accepts TCP to the
address and port only from the `allow` prefixes on traffic entering the VRF:

```
iifname "infra" ip saddr { 198.51.100.11/32, 198.51.100.12/32, 198.51.100.13/32 } ip daddr 192.0.2.10 tcp dport 8080 accept comment "routier: web in VRF infra"
```

`nftables.disable_auto_rules` removes this rule like the other automatic
allows. `routier-ui` also closes connections whose source is outside `allow`,
so the list holds even when the input chain accepts more. Clients still
authenticate with a bearer token or a session, as on the main listener.

## Status

System > Certificates shows the certificates being served, with
their issuer, expiry, and the last issuance error. The same data is available
from `GET /api/web/tls`.
