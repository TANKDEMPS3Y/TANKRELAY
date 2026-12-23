# TANK Relay Linux security

## Service and listener boundaries

The service runs as root, the administrator identity used to install it. The
installer does not create a separate Linux user or group. The unit keeps
systemd filesystem and namespace restrictions and limits writable paths to
TANK Relay's runtime directories. Root can bind the temporary TCP/8080 portal
on hosts that deny unprivileged binds.

Country SOCKS5 listeners bind to `127.0.0.1`. The only public listener is the
temporary upload portal on TCP/8080, started in the foreground by an
administrator with `sudo tankrelay accounts add`. TANK Relay does not change
firewall or NAT settings. Limit inbound TCP/8080 to the transfer client's
address where possible and remove the rule after use.

Country listeners send destinations through the selected country's upstream.
They reject unsupported ports and fail a request if the upstream is unavailable.
Allowed TCP ports: 80, 443, 8080 and 8443. Allowed UDP ports: 80, 443, 3478,
8080, 8443 and 49152–65534. TCP and UDP port 53 are blocked.

Send domain names to SOCKS5 (`socks5h://127.0.0.1:9080` for Germany) and disable
direct fallback in the client. A proxy cannot intercept a client's local DNS,
WebRTC or other traffic sent outside SOCKS5. The relay still needs networking
for server discovery, account verification and upstream connections.

## Account data

Config is stored in `/etc/tank-relay/config.json`; account data and the
matching encryption key are under `/var/lib/tank-relay/accounts/`. Config and
data directories use mode `0700`; config, account records, and `secret.key`
use mode `0600`. Keep the key with the account records in private backups.
Encryption does not protect those files from root or another reader who can
access both records and key.

The package installer preserves existing config and account files and changes
their ownership to root so the root service can use the existing key and
credentials. The migration does not replace the key.

## Transfer transport

The temporary account transfer uses application-level AES-GCM and HMAC proofs
over HTTP. It is not TLS/HTTPS: network metadata, session paths, challenge
values, and some response fields are not hidden by transport encryption.
Synthetic protocol tests are not an independent cryptographic audit. Do not
enter a Firefox password into the transfer URL.

The transfer archive excludes the Firefox password and the Windows-side
`secret.key`. Linux creates its own encrypted account record and key. Temporary
import files are removed during normal cleanup; this is not secure disk
erasure, and a crash can leave temporary data behind.

## Uninstall and backups

`sudo ./uninstall.sh` preserves config, account data, keys, country state,
logs, and migration backups. `sudo ./uninstall.sh --purge` explicitly removes
those paths. Back up `/etc/tank-relay/config.json`,
`/var/lib/tank-relay/enabled-countries`, `/var/lib/tank-relay/country-accounts.json`,
`/var/lib/tank-relay/countries/`, and the complete
`/var/lib/tank-relay/accounts/` directory together.
