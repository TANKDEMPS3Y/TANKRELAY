# TANK Relay Login for Windows

TANK Relay Login is a focused Windows 10/11 AMD64 app for transferring one
Mozilla account to a TANK Relay server. It does not connect a VPN, install a
service, set autostart, change Windows proxy settings, or require administrator
rights for ordinary use.

## Requirements

- Windows 10 version 1809 or later, or Windows 11, AMD64.
- Microsoft Edge WebView2 Runtime. The app uses Microsoft's WebView2 component
  to show Mozilla's real account pages. If it is missing, install the Evergreen
  Runtime from <https://developer.microsoft.com/microsoft-edge/webview2/> and
  restart the app.
- A matching Phase 5.1 TANK Relay server and its Core/manager binaries.
- Reachability from this PC to the server's temporary TCP/8080 listener.

The app and its Flutter, Visual C++, graphics, and Core files are portable in
the extracted directory. WebView2 Runtime is a Windows prerequisite and is not
installed or updated by this app.

## Transfer an account

1. On the Linux server, set an address reachable from the Windows PC if needed.
   Use the server's LAN address when both devices are on the same network; use
   the VPS public address for connections over the internet:

   ```sh
   sudo tankrelay config set public-ip YOUR_REACHABLE_SERVER_IP
   ```

2. Permit inbound TCP/8080 in the provider firewall/NAT for this transfer.
   Restrict the rule to the Windows client's public IP where possible.
3. Start the foreground one-time portal and keep the terminal open:

   ```sh
   sudo tankrelay accounts add
   ```

   The command prints the full upload address and a random session password.
   Treat both as temporary secrets. The portal closes after one authenticated
   transfer, an authenticated import failure, cancellation, or at most 15
   minutes. Run the command again for another account.
4. Extract `TANK-Relay-Login-Windows-x64.zip` to a folder and run
   `TANK-Relay-Login.exe` from that folder. Do not move the executable away from
   its `core` and Flutter files.
5. Enter the exact upload URL and session password printed by the server, your
   Firefox account email and password, then choose **LOGIN AND TRANSFER
   ACCOUNT**. The Firefox password is kept locally for the attempt and filled
   only into a trusted top-level Mozilla account page. Mozilla performs the
   sign-in and handles CAPTCHA, email codes, and confirmation in the WebView2
   browser.
6. Wait for the app to report that the server confirmed import. Linux refreshes
   the Mozilla token, verifies Guardian access, stores the account with the
   Linux server's own key, and reloads the live account pool. The portable
   login removes its isolated local Core data on normal close. To keep an
   account in the full Windows VPN app's store, use that app's Accounts flow.
7. Close the temporary firewall rule after the portal has closed.

The full Windows VPN app also has **Send an account to TANK Relay** under its
Accounts menu. It uses the existing local Mozilla browser flow; the focused
portable app is useful when only account transfer is needed.

## Download checks

The build script produces these files in `dist`:

- `TANK-Relay-Login/`: portable directory.
- `TANK-Relay-Login-Windows-x64.zip`: archive containing that directory.
- `TANK-Relay-Login-SHA256SUMS.txt`: SHA-256 hashes for the archive and the
  directory's internal manifest.
- `TANK-Relay-Login/SHA256SUMS.txt`: hashes for every file in the directory.

To check the downloaded ZIP against the external manifest, run PowerShell in
the directory containing both files:

```powershell
$line = Get-Content .\TANK-Relay-Login-SHA256SUMS.txt |
  Where-Object { $_ -like '*TANK-Relay-Login-Windows-x64.zip' }
$expected = ($line -split '\s+')[0]
$actual = (Get-FileHash .\TANK-Relay-Login-Windows-x64.zip -Algorithm SHA256).Hash.ToLowerInvariant()
if ($actual -ne $expected) { throw 'TANK Relay Login ZIP checksum mismatch.' }
```

## Build from source

The repository's build script targets Windows AMD64 and creates the directory,
ZIP, checksums, and an extracted-copy launch/cleanup smoke test:

```powershell
.\scripts\build-relay-login.ps1
```

The validated environment uses Flutter 3.50.3 and Go 1.27.5 in WSL. Windows
PowerShell 5.1 or 7 is supported. The script builds the restricted Windows Core
through WSL and uses Windows directory junctions for Flutter plugins where
symlink privilege is unavailable. `-SkipPub` uses already-resolved Flutter
dependencies; `-SkipLaunchTest` omits only the extracted GUI smoke test.

## Failure and cleanup

If the Windows app reports that transfer did not complete, the Linux account
may still have been stored if the server failed while reloading its manager or
sending the acknowledgement. Check `sudo tankrelay accounts list` before
retrying. A new transfer for the same email updates that account.

On normal close, the app closes WebView2, clears its cookies and cache, shuts
down only the Core process it started, and removes its owned temporary data.
This is best-effort cleanup, not secure disk erasure; a forced system shutdown
can interrupt cleanup. See [SECURITY.md](SECURITY.md) for transport and
credential details and [ACCOUNTS.md](ACCOUNTS.md) for server-side behavior.

Real Mozilla/CAPTCHA sign-in, public-VPS reachability, restart acceptance, and
two-account acceptance are recorded separately in
[reports/PHASE5.1-E2E.md](reports/PHASE5.1-E2E.md).
