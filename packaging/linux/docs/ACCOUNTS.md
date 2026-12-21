# Accounts and the temporary transfer portal

TANK Relay stores account records under `/var/lib/tank-relay/accounts/`.
Keep the complete directory, including `secret.key`, together in backups.
OAuth tokens and optional saved Firefox Account passwords are encrypted with
AES-256-GCM. Root owns the account files and key; permissions keep them private.

The upload portal is not a persistent web service. To receive one account,
start the monochrome manager and choose **1. Add Firefox Account**, or run the
same operation directly:

```sh
sudo tankrelay accounts add
```

If no public server IP is configured, the command asks for one; enter `0` to
cancel without starting the portal. It runs in the foreground, prints a
temporary address and session
password, and opens TCP/8080 for one authenticated upload for at most 15
minutes. It shuts down after success, an authenticated import failure,
cancellation, or expiry. Run it again for each account. Do not share or log
the session password. Use a provider firewall rule limited to the client IP
and remove that rule after transfer when possible.

The Windows client sends one native Arman account backup protected with
application-level AES-GCM encryption. The transport is HTTP, not HTTPS, so
network metadata and request fields are visible. The Firefox password is
entered only into Mozilla's trusted sign-in page by the client and is not sent
to Linux. A successful import confirms storage and manager reload; it does not
prove that a country route or exit address works.

Useful commands:

```sh
sudo tankrelay accounts list
sudo tankrelay accounts test ACCOUNT_ID
sudo tankrelay accounts remove ACCOUNT_ID
```

Account maintenance commands require the service to be stopped when they
modify or test stored credentials. The CLI reports lock conflicts rather
than racing the running manager.
