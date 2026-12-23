# Accounts and the temporary transfer portal

TANK Relay stores account records under `/var/lib/tank-relay/accounts/`.
Keep the complete directory, including `secret.key`, together in backups.
OAuth tokens and optional saved Firefox Account passwords are encrypted with
AES-256-GCM. Root owns the account files and key; permissions keep them private.

## Assign accounts to a country

Use **6. Enable Country** in `sudo tankrelay`. Choose a country, then one or
more free account numbers, separated by commas. **A** starts a transfer and
refreshes the list. A new import stays free until selected. Each account can
belong to only one country. Failover uses only that country's accounts.

**22. Country Manager** (`sudo tankrelay country-manager`) shows the assignments
in priority order. You can add or release several accounts at once. Disabling
a country reserves its accounts. Release them explicitly to move or delete
them. Assign a replacement or disable the country before releasing its last
enabled account. Releasing an account keeps the sign-in on disk.

On the first upgrade from shared accounts, the manager distributes enabled
accounts in priority order across the previously enabled countries, cycling
through the list. Countries left without an enabled account are disabled.
Check the result with `sudo tankrelay country-accounts list`. Back up
`/var/lib/tank-relay/country-accounts.json` with the rest of the runtime data.

## Transfer an account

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

The Windows and Android clients send one native Arman account backup protected with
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

Stop the service manually before `accounts test`. The CLI automatically stops
and restores an active service for confirmed deletion and country changes.
This briefly interrupts all listeners. A failed restart can leave saved
changes in place; inspect `sudo tankrelay status` and `sudo tankrelay logs`.
