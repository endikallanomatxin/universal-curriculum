# Browser sessions

Session secrets are stored only as hashes. A session expires after 30 days of
inactivity, refreshes its activity at most once per day and rotates its token
after seven days. Session use locks the row to serialize concurrent rotation.

Rotation retains the previous token hash for one minute, enough for requests
already in flight to finish within the server's HTTP timeouts. Requests using
that previous token authenticate with the same user and CSRF token, but neither
rotate, refresh activity nor set a cookie. They therefore cannot erase or
overwrite the new token. The old token stops authenticating after the grace
period; its raw secret is never stored.

Logout with either the current token or a previous token still within its grace
period deletes the whole session. Password recovery likewise deletes session
rows, immediately invalidating both token hashes.
