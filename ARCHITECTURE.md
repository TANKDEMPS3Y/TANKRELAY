# TANK Relay architecture

## Process layout

TANK Relay runs one Go process. It shares an encrypted account store across
independent country supervisors. Each enabled country has its own account
pool, controller, state folder and loopback SOCKS5 listener.

```text
systemd: tank-relay-proxy.service (root)
└── /usr/local/libexec/tank-relay/tank-relay
    ├── encrypted account store and exclusive assignments
    ├── DE pool → DE supervisor → Core controller → 127.0.0.1:9080
    ├── US pool → US supervisor → Core controller → 127.0.0.1:9082
    └── ... one independent chain per enabled country
```

The Core package remains at `core/cmd/arman-vpn-core` and keeps the upstream
Go module `github.com/armanlife/arman-vpn-client/core`. The manager source
remains at `core/cmd/arman-proxy-manager`; its installed binary is named
`tank-relay`. This preserves source compatibility while presenting TANK Relay
as the product.

## Country lifecycle

The manager validates country codes against the fixed 50-country mapping,
acquires a pass from the country's account pool, and creates a Core controller
using the country's server candidates and independent selection/status files.
Only after controller initialization succeeds does it bind the listener to
`127.0.0.1`. This keeps an enabled country with a failed or pending startup
from appearing as an active listener. Each supervisor retries failures with a
bounded exponential delay. A failed country does not cancel another
supervisor.

The selected country list is kept in
`/var/lib/tank-relay/enabled-countries` and restored on process start. An
empty list is a valid idle state; the manager remains available for control
but creates no country controller or SOCKS listener.

## Country isolation and connection selection

An ID may appear only once in `country-accounts.json`. Each pool receives its
country's enabled IDs in assignment order. Pass acquisition, refresh and quota
failover are serialized within that pool. On startup, a saved active account
is used only if it remains in the pool. Imports refresh the pools with the
same membership rule. A newly imported account is free until assigned.

On HTTP/2 startup, a country with multiple servers can measure up to three
distinct addresses, preferring different cities. The relay times up to two
CONNECT requests per candidate to `www.google.com:443` over the upstream. It
allows eight simultaneous probes globally, waits at most three seconds for
measurements and allows 250 ms for alternatives after the first success. It
reuses the winning session and closes the others. A cached choice is reused
for up to 30 minutes on later starts if it still belongs to the country.
Normal connection attempts and recovery stay within that country's list.

With the default one-session HTTP/2 setting, overlapping tunnels can trigger
one background dial. New tunnels rotate across available sessions. The extra
session is retired after 90 seconds idle. Periodic health checks do not extend
its lifetime. `proxy.disable_relay_burst` turns off this behavior. Country
SOCKS5 listeners expose only CONNECT and CONNECT-UDP via their own controller.

## Filesystem layout

- `/etc/tank-relay/config.json`: Core configuration, mode `0600`.
- `/var/lib/tank-relay/accounts/`: account records and encryption key.
- `/var/lib/tank-relay/enabled-countries`: durable country selection.
- `/var/lib/tank-relay/country-accounts.json`: ownership and priority by country.
- `/var/lib/tank-relay/countries/CODE/`: active account, server selection and status.
- `/var/log/tank-relay/`: daily manager logs in an owner-only directory;
  systemd journal also receives stderr.

All mutable runtime directories are on the Linux filesystem. Runtime secrets
are not stored in the Windows-mounted source worktree.

## Control plane

`/usr/local/bin/tankrelay` delegates country changes to the Go manager. The CLI
uses `flock` to serialize edits, stops an active service before changing
ownership and restores it on exit. Mutations also require exclusive runtime
and configuration locks. This prevents old controllers from continuing to use
a transferred account. The manager commits ownership before enabling a country.
Exiting the menu leaves systemd running.

## Verification boundary

### Temporary account bridge

`tankrelay accounts add` runs a separate foreground Core process with a
single-use TCP/8080 portal, rather than changing the manager's public surface.
The Windows app uses its existing Mozilla browser/WebChannel flow, then its
local Core exports only that account in the native backup layout and sends an
application-encrypted payload. Linux verifies Mozilla refresh and Guardian
access before native storage and private-socket pool reload. The local manager
control socket is `/var/lib/tank-relay/account-manager.sock`, mode `0600`.
The zero-country manager also provides this control socket. Existing country
runtimes and the enabled-country file are not replaced by account reload.

The upload listener closes on completion, cancellation or session expiry
(maximum 15 minutes); handlers drain before temporary session buffers are
cleared. This is not an OAuth redirect listener, TLS endpoint or web dashboard.
Account testing requires a manual stop. The CLI handles the stop and restore
around confirmed deletion; the account store rejects deletion of assigned IDs.
See [ACCOUNTS.md](ACCOUNTS.md) and [SECURITY.md](SECURITY.md).

The portable `TANK-Relay-Login.exe` is a separate focused Flutter entry point.
It starts its matching Core only after the user submits the form, passes
`-relay-login` and a newly created temporary data directory, and keeps the
process attached to the app's standard input lifetime. This mode does not run
VPN, TUN, WARP, updater, autostart, or system-proxy startup. The Core exposes
only its authenticated loopback login API. WebView2 uses a temporary profile;
the app closes that view and retries owned temporary-directory cleanup after
the Flutter engine exits.

### Evidence

Local fixture tests verify controller and listener isolation. The WSL
installation report records real install and lifecycle evidence. Real Firefox
authentication, simultaneous Mozilla routes, and exit-country verification
require a local interactive account sign-in and are not implied by fixture
tests or WSL service startup.
