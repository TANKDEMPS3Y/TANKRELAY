# Phase 5.1 Windows-to-VPS E2E record

Date: 21 December 2026

This record separates local build and UI smoke checks from real Mozilla and
public-network acceptance. It contains no account password, portal password,
OAuth token, or VPS secret.

## Current evidence

| Check | Result | Evidence boundary |
|---|---|---|
| Portable Windows AMD64 package and extracted copy | PASS (local) | Final ZIP: 22,247,012 bytes; SHA-256 `1fe9f5b32ed62ac9e6511cee40fc79c1a2890ba0ea1f713bdfb761d889b87d10`; the internal manifest and all 99 listed files verified. |
| Start the extracted app and close its window | PASS (local) | The `TANK Relay Login` title appeared; the blank form closed normally with exit code 0. The login button was not pressed. |
| Start Core before submission | PASS for blank-form launch | Core process IDs were compared before and after the GUI run; no new Core started. No login attempt was made. |
| WebView2 Runtime on the build machine | Present | Edge WebView2 application directories were found under `C:\Program Files (x86)\Microsoft\EdgeWebView\Application`. This does not establish availability on a clean Windows PC. |
| Blank-form idle sample | PASS (local; UI process only) | 20.03s sample: CPU delta 0s; RSS 108,668 to 108,432 KiB; private bytes 103,424 to 103,188 KiB; threads 21 to 22; handles 307. No login, WebView2 session, or Core. |
| Real Mozilla sign-in, CAPTCHA, and account verification | NOT TESTED | No real Mozilla account was used. |
| Public Windows-to-VPS TCP/8080 reachability | NOT TESTED | No public VPS, provider firewall, or NAT path was exercised. |
| Encrypted import, Linux persistence, and manager reload with a real account | NOT TESTED | Automated mock/import tests are recorded in the Phase 5 report and do not count as this acceptance. |
| Country SOCKS5 listeners and active connection during a real import | NOT TESTED | Preserved by synthetic service tests only. |
| VPS restart and account persistence after restart | NOT TESTED | No public VPS acceptance run was performed. |
| Two-account sequence and second account update | NOT TESTED | No real accounts were transferred. |
| Login cancellation, forced Windows exit, and temporary-data cleanup after login | NOT TESTED | The package smoke check closes the untouched form normally. Secure erasure is not promised. |

## Procedure for a real acceptance run

1. Use a disposable Windows PC with WebView2 Runtime and a disposable Mozilla
   account. Do not record passwords, OAuth tokens, session passwords, or
   account ZIP contents.
2. On the target Linux VPS, record the account list, account-store key identity,
   enabled country mapping, listener addresses, and one active SOCKS5 test
   connection. Keep those observations outside credential-bearing logs.
3. Allow inbound TCP/8080 only from the Windows client's public address where
   possible, then run `sudo tankrelay accounts add` in a foreground terminal.
4. Transfer the first account through the Windows app. Capture timestamps,
   redacted UI outcomes, process names, Core exit time, temporary directory
   presence before/after, and server-side account/listener observations.
5. Confirm that the Linux account is listed, its token verifies, the manager
   reload succeeded, the original country listeners kept their addresses, and
   the active connection completed without restarting the manager.
6. Start a fresh one-time portal and transfer a second account. Recheck both
   accounts, the same server key, country mapping, listeners, and connections.
7. Restart the VPS, then confirm both accounts and the intended country
   listeners return. Close the temporary firewall rule.
8. Report each observation as PASS, FAIL, or NOT TESTED. Keep secrets out of
   screenshots, shell history, logs, and this report.

Until that procedure is performed, the public-network and genuine Mozilla rows
remain NOT TESTED. A loopback fixture, local GUI launch, or WSL test is not
evidence for them.
