# TANK Relay feasibility and implementation audit

Date: 2026-12-20

## Scope and source revisions

- Arman VPN Client: `d42be7573ae36d512dd178b54b61304174a53c3e`
- Tor Automate reference: `2c9f58aef615c5a7865f8a5ef80065d34fc548cc`
- Build and test host: Ubuntu 24.04.5 LTS under WSL2, Linux `amd64`, 4 CPUs
- Go toolchain: Go 1.27.5, installed under the WSL user's home directory

The upstream and reference Git working trees remain unchanged.

## Findings

The stock Core service is single-location. `service.proxyEngine` owns one listener and one upstream controller for the configured location ([engine.go](core/internal/service/engine.go)); `service.Daemon` holds one engine ([daemon.go](core/internal/service/daemon.go)). Its config likewise has one `proxy.listen` and one `proxy.country` ([config.go](core/internal/config/config.go)). Running several stock daemons would also duplicate process-wide configuration and shared account state.

The lower-level Core packages provide a plausible basis for one manager process with several country engines. `proxy.NewController` accepts a selected server, country candidates, a status path, failover state, and an optional shared `AccountPool` ([controller.go](core/internal/proxy/controller.go)). `proxy.NewSOCKSServer` accepts a tunnel opener, and `proxy.ServeSOCKS` serves an independent listener. An orchestrator can therefore own one controller, loopback listener, selection state, and status path per enabled country while keeping the existing account store and pool in one process.

This is source-level feasibility only. No account-backed, simultaneous multi-country connection or exit-country check has been performed yet.

## Local two-country controller proof

The Core worktree contains `core/cmd/arman-proxy-manager/multi_country_test.go`.
It creates two independent local HTTP/2 CONNECT fixtures (labelled `DE` and
`US`), constructs one `proxy.Controller` and one `proxy.SOCKSServer` per
fixture, and binds both SOCKS listeners to ephemeral `127.0.0.1` addresses.
Each SOCKS connection is sent through its corresponding controller and must
receive that fixture's country marker. The test passed on WSL Ubuntu 24.04:

```
go test -mod=readonly ./cmd/arman-proxy-manager \\
  -run '^TestTwoCountryControllersServeIndependentLoopbackSOCKS$' -count=1
```

This proves independent controller and listener lifecycles with Core's local
transport implementation. It deliberately uses synthetic passes and local
fixtures; it does not prove Firefox authentication, Mozilla availability, or
the public exit country.

### Shared account concurrency and resolution

Each controller has its own renewal lock and renewal and quota-monitor loops. All can call the shared `AccountPool`. The manager worktree now serializes `AcquirePass` with a pool-level mutex, so account selection, refresh, quota observation, and persisted active-account state form one transaction across country controllers. A concurrent acquisition test and race test cover this change. The Core package remains single-location when used without the manager.

### State and process ownership

Each country needs its own listener, controller, status file, selection file, and `ServerFailover`; the stock daemon's single selection and status paths cannot represent several locations independently. Keep one owner for Core's process-wide settings such as upstream IP family, DNS, upstream proxy, and WARP. WARP is a process-wide engine, so per-country WARP behavior is outside the initial proof.

The active country list and fixed port mapping come from Tor Automate's source. The extracted mapping covers 50 entries, from `DE` on port `9080` through `TN` on port `9129`. At runtime, a country must also exist in Arman's current server list before the manager can claim it is available.

## Build and test evidence

- Unmodified Core Linux build succeeded:
  `go build -mod=readonly -o "$HOME/.cache/arman-vpn-core-baseline" ./cmd/arman-vpn-core`
- The unmodified `go test -mod=readonly ./...` initially failed in two WSL-specific paths:
  - `TestDialUpstreamFollowsIPVersion` binds `::1` but this WSL image's `/etc/hosts` maps `localhost` only to IPv4.
  - The external SOCKS fixture test found Windows `curl.exe` through WSL's interop `PATH`; that executable could not reach the WSL loopback listener.
- The IPv6 test passed with a temporary Go overlay using the existing `ip6-localhost` alias. The full upstream suite then passed when the command's `PATH` was restricted to the WSL Go toolchain and Linux directories, selecting `/usr/bin/curl`. No upstream source file was edited for these environment adjustments.

These results are WSL Ubuntu 24.04 amd64 results. Local fixture resource samples, validation of the installed systemd unit, and a real WSL service lifecycle are recorded, but they are not production deployment validation. Ubuntu Server 22.04/24.04/26.04, native ARM64, live account authentication, simultaneous real country exits, and production resource benchmarks remain untested.

## Remaining required proof

For 1.0.28, assign separate authorized Firefox accounts to two countries in an isolated data directory. Run both controllers through their fixed loopback SOCKS5 ports, verify each public exit IP and country independently, and observe each pool during concurrent use and renewal. Confirm a country is connected with a live exit check.

## Phase 2 implementation and evidence

This section records the historical Phase 2 design. The current service runs as root, uses dedicated country pools and installs from verified binaries. See [ARCHITECTURE.md](ARCHITECTURE.md) for the current design.

A production-oriented manager implementation now lives in the Core worktree at `core/cmd/arman-proxy-manager`. It uses the Core account store and server-list cache, restores enabled country codes, validates Tor Automate's fixed ports, binds each active listener to `127.0.0.1`, and starts one controller/SOCKS server pair per country. Each country has an independent retry supervisor; a startup failure or listener exit is retried for that country without cancelling the other supervisors. The installed service unit is `systemd/tank-relay-proxy.service` and runs as the restricted `tank-relay` user.

Because the Core account pool is shared by all country controllers, `AccountPool.AcquirePass` is serialized by a pool-level mutex in the manager worktree. This prevents concurrent renewals from racing account selection and persisted state. OAuth access and refresh tokens, along with the optional Firefox password, are encrypted with AES-256-GCM under an owner-only key in the account store. Legacy plaintext tokens migrate on first read. A missing key now fails a credential replacement without recreating the key or destroying the previous file. Account directories and files are owner-only on POSIX, and configured SOCKS username/password authentication is passed to each country listener.

The following local evidence is available:

- `go test -mod=readonly -overlay=... ./...`: PASS on WSL Ubuntu 24.04.5 amd64. The overlay only changes the existing IPv6 test's `localhost` alias from `localhost` to `ip6-localhost`; the WSL image maps `localhost` to IPv4 for that test. The command also restricts `PATH` to Linux tools so WSL does not select Windows `curl.exe`.
- `go test -race ... ./cmd/arman-proxy-manager ./internal/accounts ./internal/proxy`: PASS.
- `go build` with `GOOS=linux GOARCH=amd64` and `GOOS=linux GOARCH=arm64`, for both the manager and Core CLI: PASS as cross-compilation. No ARM64 hardware was available for native execution.
- Local two-country HTTP/2 fixture: PASS. The fixtures use synthetic passes and loopback upstreams, so this is an integration proof for Core wiring only.
- Local fixture resource samples for 0, 1, 2, and 4 controllers: recorded in [`PERFORMANCE-REPORT.md`](PERFORMANCE-REPORT.md). These are process measurements of the test fixture, not production Mozilla network measurements.
- Account-backed Firefox sign-in, simultaneous real country routes, exit IP/country checks, and route isolation against Mozilla: BLOCKED / NOT TESTED. No result is claimed for those paths.

The complete acceptance matrix, including WSL versus production Ubuntu labels, is in [`ACCEPTANCE.md`](ACCEPTANCE.md).

## Phase 3 source installation and WSL evidence

The source installer now builds both real binaries from this worktree, installs
the TANK Relay CLI and service unit, uses root for the service,
and stores configuration separately from account and runtime data. In WSL
Ubuntu 24.04.5 AMD64 with systemd, the installer passed two consecutive runs.
The actual installed unit passed `systemd-analyze verify`; stop, start,
restart, country-state persistence, disable-all, listener absence, and menu
exit were exercised. The observed owner-only modes and installed idle resource
sample are recorded in [`reports/WSL-INSTALLATION-REPORT.md`](reports/WSL-INSTALLATION-REPORT.md).

No Firefox Account was entered. Authentication, live Mozilla traffic,
simultaneous real country exits, and public exit-IP/country checks remain
blocked. WSL results do not establish Ubuntu Server compatibility; native
ARM64 execution was not available.
