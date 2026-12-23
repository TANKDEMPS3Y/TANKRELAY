# TANK Relay security

## Listener exposure

Every country SOCKS5 listener binds to `127.0.0.1`. Inactive countries do not
open country ports. The Phase 5 `tankrelay accounts add` command is the
exception: it starts a temporary wildcard TCP/8080 upload listener, in the
foreground, for a single account and at most 15 minutes. Success, an
authenticated import failure, cancellation or expiry closes it. No permanent
HTTP admin listener or public SOCKS proxy is added.

No firewall or NAT rule is changed. Limit inbound TCP/8080 to the Windows
client's IP when possible. Public/provider reachability has not been tested;
see [ACCOUNTS.md](ACCOUNTS.md) and [Phase 5](reports/PHASE5-REPORT.md).

## Country routing and DNS

The relay accepts TCP ports 80, 443, 8080 and 8443 via CONNECT and UDP ports
80, 443, 3478, 8080, 8443 and 49152–65534 via CONNECT-UDP. Other ports,
including DNS on port 53, are refused. A failed tunnel is never retried as a
direct connection to its destination or with another country's account.
The service still connects to control services and resolves upstream servers.

Have the client pass hostnames to SOCKS5 (`socks5h`) and disable client-side
direct fallback. Local DNS, WebRTC and applications that bypass the listener
are outside the relay's control. Country ownership applies to the relay's
account store. Keep `country-accounts.json`, `enabled-countries` and the
`countries/` directory with the account store in private backups.

## Account bridge transport

The Windows Core creates a one-account native Arman ZIP and wraps it with
AES-256-GCM using keys derived with HKDF-SHA256 from a random 32-byte temporary
session password and session ID. The challenge/upload and import result use
HMAC-SHA256 proofs; proof comparisons use constant-time library functions.
The receiver accepts one authenticated upload per session, checks expiry,
and bounds payloads to 16 MiB. ZIP validation also bounds file count and
uncompressed sizes and rejects duplicate account entries and invalid paths.
Synthetic tests check protocol correctness and invalid-input handling; they
are not an independent cryptographic audit or a formal protocol security proof.

This is application-encrypted **HTTP, not TLS/HTTPS**. Network metadata,
session paths, challenge values and response fields (including account email)
are not hidden by transport encryption. Treat the terminal's temporary password
as a secret and transfer it over a trusted channel. The printed address is not
a Mozilla login page; never enter a Firefox password there.

The client waits for an authenticated result after Linux token refresh,
Guardian verification, native import and manager reload. A lost response or
reload failure can leave an imported account while the client reports an
error. A success result does not prove a particular country's exit IP or
SOCKS traffic works.

The transfer archive excludes the Firefox password and client `secret.key`. Linux
extracts the native backup into a private temporary directory under its data
directory and removes it on normal success/failure/cancellation. During import,
this directory can contain sensitive credential data. Cleanup is not secure
disk erasure and an abrupt process/host crash may leave temporary files.
Selected plaintext buffers are cleared on a best-effort basis; Go/Dart strings,
runtime copies, swap and crash dumps are not guaranteed to be erased.

## Service identity and systemd

The service runs as root, the administrator identity used to install it. The
installer does not create a separate Linux user or group. The unit retains
systemd filesystem and namespace restrictions and limits writable paths to
TANK Relay's runtime directories. Root access allows the service to bind the
temporary TCP/8080 portal on hosts that deny unprivileged binds.

## Runtime data

- `/etc/tank-relay/` is owned by `root:root`, mode `0700`.
- `/etc/tank-relay/config.json` is mode `0600`.
- `/var/lib/tank-relay/` and account subdirectories are owned by root and mode `0700`.
- Encrypted account records and `secret.key` are mode `0600`.
- `/var/log/tank-relay/` is owned by root and mode `0700`.

The Go Core secure-file writer atomically replaces private files and preserves
old credential data if replacement fails. A missing key is not silently
regenerated when encrypted records exist.

## Credential handling

OAuth tokens and the optional saved account password use AES-256-GCM. The key
is kept beside the account store. Keep the full account directory together
when backing up or migrating; encrypted records without their matching key
cannot be recovered.

This storage encryption does not protect credentials from root or someone who
can read both the account records and their colocated key. Filesystem access
controls and protection of complete backups remain essential.

The portable Windows form keeps the Firefox password in local memory for one
attempt and fills it only on the trusted top-level Mozilla account page; the
Mozilla page submits it. CAPTCHA and verification codes remain in that page.
Neither the Firefox password nor CAPTCHA is sent to Linux. The full app's
existing sign-in dialog remains available as a separate path. Never place real
credentials or session passwords in process arguments,
environment variables, test fixtures, source, logs, chat, or commits. Test
fixtures in this project contain synthetic values only.

The focused Windows app uses a temporary WebView2 profile and clears cookies
and cache when the view closes. Normal-close cleanup is best effort; a forced
exit can interrupt it. The app needs the Microsoft Edge WebView2 Runtime, which
is a Windows prerequisite and is not installed by the portable package.

## WSL

The project source is on `/mnt/d`, a Windows-mounted filesystem. Its displayed
Linux permissions do not establish private-file protection. TANK Relay keeps
config, encrypted account data, key material, state, and logs under Linux
paths in `/etc`, `/var/lib`, `/var/log`, and `/run`.

## Upstream identity

TANK Relay is independent. Mozilla provides neither TANK Relay's software nor
its support. The existing Arman Core networking engine and its upstream
dependencies remain attributed to their source projects.
