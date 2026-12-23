<div align="center">

<a href="app/assets/brand/tank-relay-icon.png"><img src="app/assets/brand/tank-relay-icon.png" alt="TANK Relay logo" width="128"></a>

# TANK Relay

**Your accounts. Your relay. Your control.**

[🇮🇷 فارسی](README.fa.md) &nbsp;·&nbsp; **🇬🇧 English**

[![Latest release](https://img.shields.io/github/v/release/TANKDEMPS3Y/TANKRELAY?style=for-the-badge&logo=github&label=Latest%20release)](https://github.com/TANKDEMPS3Y/TANKRELAY/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/TANKDEMPS3Y/TANKRELAY/total?style=for-the-badge&logo=github&label=Downloads)](https://github.com/TANKDEMPS3Y/TANKRELAY/releases)
[![License](https://img.shields.io/github/license/TANKDEMPS3Y/TANKRELAY?style=for-the-badge&label=License)](LICENSE)

</div>

---

TANK Relay is a self-hosted relay manager for people who want to run and manage country-specific SOCKS5 endpoints on their own Linux server. Add Mozilla accounts through a short-lived encrypted transfer from the Windows or Android sign-in app, choose the countries you need, and manage the service from a straightforward terminal interface.

> **Independent project:** TANK Relay is not made, owned, sponsored, or endorsed by Mozilla. Mozilla account availability, quotas, and access are governed by Mozilla.

## ✨ What you get

- **One relay, many countries:** independently supervised country connections and local SOCKS5 listeners.
- **Dedicated accounts:** give each country one or more accounts. A country can switch only between its own accounts.
- **A predictable port map:** country endpoints use ports `9080`–`9129`; only enabled countries open listeners.
- **A server you control:** run the manager as a systemd service on a supported Ubuntu Server host.
- **Simple operations:** use the `tankrelay` terminal menu to manage accounts, countries, proxies, and the service.
- **Resilient connections:** independent retry and recovery so an issue with one country does not have to take down the others.
- **Protected account data:** passwords and OAuth tokens are encrypted at rest with AES-256-GCM; account storage and keys are kept in private server directories.
- **A focused sign-in flow:** add an account from Windows or Android without turning those sign-in apps into VPN clients.
- **A temporary transfer portal:** account transfer uses a one-time, password-protected server session that expires after at most 15 minutes.

## 📦 Downloads

Get the current release from **[GitHub Releases](https://github.com/TANKDEMPS3Y/TANKRELAY/releases/latest)**.

| Platform | Download | What it does |
|---|---|---|
| Windows 10/11 · x64 | [TANK-Relay-Login-Windows-x64.zip](https://github.com/TANKDEMPS3Y/TANKRELAY/releases/latest/download/TANK-Relay-Login-Windows-x64.zip) | Portable account sign-in and transfer app |
| Android | [TANK-Relay-Login-Android-1.0.26.apk](https://github.com/TANKDEMPS3Y/TANKRELAY/releases/latest/download/TANK-Relay-Login-Android-1.0.26.apk) | Account sign-in and transfer app; universal APK |
| Linux server · AMD64 / ARM64 | One-command installation below | Prebuilt relay manager and country SOCKS5 endpoints |

The Windows ZIP contains a portable directory. Extract the **whole ZIP** and keep its files together; run `TANK-Relay-Login.exe` from the extracted folder. The Windows app requires Microsoft Edge WebView2 Runtime. The Android app is a sign-in and transfer companion; it does not provide a standalone VPN connection.

## 🚀 Quick start: Linux relay server

### Requirements

- Ubuntu Server `22.04`, `24.04`, or `26.04` on AMD64 or ARM64.
- `systemd`, trusted CA certificates, and standard Ubuntu utilities.
- Root/sudo access and Internet access to GitHub. No Go, Flutter or compiler is needed.

Install the prebuilt release (architecture is detected automatically). Missing runtime utilities are installed through apt; application code is never compiled on the server:

```sh
sudo bash -c 'f=$(mktemp) && curl -fsSL https://raw.githubusercontent.com/TANKDEMPS3Y/TANKRELAY/main/install.sh -o "$f" && bash "$f"; rc=$?; rm -f "$f"; exit "$rc"'
```

Then open the management menu:

```sh
sudo tankrelay
```

The first run starts with **zero countries enabled**. Choose **6. Enable Country**, pick a country, and enter one or more free account numbers (such as `1,3`). Choose **A** to import an account and refresh the list. To start a transfer directly:

```sh
sudo tankrelay accounts add
```

See the complete [installation guide](INSTALLATION.md) for prerequisites, upgrades, migration, service checks, and uninstall options.

**Updates:** run `sudo tankrelay update` to install a prebuilt release. Configuration and accounts are preserved. If `curl` is missing, first run `sudo apt-get update && sudo apt-get install -y curl ca-certificates`.

For a [local upgrade from 1.0.26](INSTALLATION.md#local-upgrade-from-1026), verify the archive before running the old updater. Close the old menu, check `sudo tankrelay version` after the update, then reopen `sudo tankrelay`.


## 🔐 Add an account from Windows or Android

The relay server creates a temporary upload portal; the sign-in app completes Mozilla sign-in and securely transfers the account to the server.

1. On the Linux server, run `sudo tankrelay accounts add` and keep the terminal open. It displays a temporary upload address and session password.
2. Make TCP port `8080` reachable from the sign-in device for this transfer only. Where possible, restrict the firewall rule to that device's public IP. The portal accepts one authenticated transfer and expires after at most 15 minutes.
3. Open **TANK Relay Login** on Windows or Android. Enter the exact server address and session password, plus the Mozilla account credentials, then start sign-in and transfer.
4. Complete any Mozilla verification in the browser window. Wait for confirmation that the server imported the account.
5. Close the temporary firewall rule after the portal has closed.

On Windows, Microsoft Edge WebView2 Runtime is required. The sign-in app does not install a system service, change Windows proxy settings, or require administrator rights for ordinary use. See the detailed [Windows transfer guide](WINDOWS-LOGIN.md) and [browser sign-in notes](docs/BROWSER-SIGNIN.md).

## 🌍 Country proxies

In **1.0.28**, choose **22. Country Manager** or run `sudo tankrelay country-manager` to review priority, add accounts or release them. Disabling a country keeps its assignments. Before moving its last enabled account, assign a replacement or disable the country. Saving changes briefly restarts an active service. On upgrade from shared accounts, review the automatic assignments in [the migration guide](INSTALLATION.md#migration).

Arman Core compares up to three available HTTP/2 servers in that country and reuses the fastest measured connection. Parallel tunnels can use a temporary second session. Actual latency and throughput depend on your VPS, upstream and destination. See [connection settings](USAGE.md#socks5-endpoints).

Each enabled country has its own SOCKS5 listener on the Linux server, bound to `127.0.0.1` on its assigned port in the `9080`–`9129` range. Inactive countries do not open listeners. A usable account and upstream connection are required for a listener to carry traffic.

Use the `tankrelay` menu to view enabled countries, active proxies, and connection status. The complete country-to-port map is in [COUNTRIES-AND-PORTS.md](COUNTRIES-AND-PORTS.md). Listeners bind to loopback; do not expose them directly to the public internet. For remote administration, use a protected network path such as an SSH tunnel.

## 🧭 Manage the service

```sh
sudo tankrelay
```

The interactive menu covers:

| Menu area | Actions |
|---|---|
| Accounts | Add, list, remove, and inspect accounts |
| Countries | List, enable, disable, and manage dedicated accounts |
| Proxies | View active endpoints, test SOCKS5 egress, and inspect details |
| Service | Check status, start, stop, restart, and view logs |
| Maintenance | Check for updates, update, repair, or uninstall |

The service runs independently of the foreground menu. Exiting the menu or closing an SSH session does not stop active proxies.

## 🛡️ Security notes

- Keep the temporary TCP/8080 account portal restricted and short-lived; close any temporary firewall opening when transfer is complete.
- Keep `/etc/tank-relay/` and `/var/lib/tank-relay/` private. The account encryption key must remain with its encrypted account records.
- SOCKS5 listeners bind to loopback by default. Do not make them publicly reachable without adding your own secure access controls.
- Use remote hostname resolution (e.g. `socks5h://127.0.0.1:9080`) and disable fallback in the client. The relay blocks unsupported ports and never dials a failed destination directly. Traffic sent outside the proxy is outside its control.
- The Windows and Android sign-in tools are for transferring accounts to a TANK Relay server; they are not the server and do not replace a VPN client.
- Review [SECURITY.md](SECURITY.md) for additional details and responsible disclosure guidance.

## 📚 Documentation

- [Installation, upgrades, migration, and uninstall](INSTALLATION.md)
- [Windows sign-in and account transfer](WINDOWS-LOGIN.md)
- [Browser sign-in behavior](docs/BROWSER-SIGNIN.md)
- [Account handling](ACCOUNTS.md)
- [Country and port map](COUNTRIES-AND-PORTS.md)
- [Architecture](ARCHITECTURE.md)
- [Security](SECURITY.md)
- [Usage](USAGE.md)
- [Changelog](CHANGELOG.md)

## 🙏 Acknowledgements

TANK Relay uses **Arman Core** (`arman-vpn-core`) as its networking engine. Thank you to the Arman project and its contributors for creating and maintaining the core.

## 📄 License

See [LICENSE](LICENSE).

<div align="center">

**Run your relay. Keep control in your hands.**

[⬇️ Get the latest release](https://github.com/TANKDEMPS3Y/TANKRELAY/releases/latest) · [🇮🇷 خواندن راهنمای فارسی](README.fa.md)

</div>
