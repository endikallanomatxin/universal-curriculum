# Browser sessions

Session secrets are stored only as hashes. A session expires after 30 days of
inactivity, refreshes its activity at most once per day and rotates its token
after seven days. Session use locks the row to serialize concurrent rotation.

Rotation retains the previous token hash until the next rotation and accepts it
for one minute, enough for requests
already in flight to finish within the server's HTTP timeouts. Requests using
that previous token authenticate with the same user and CSRF token, but neither
rotate, refresh activity nor set a cookie. They therefore cannot erase or
overwrite the new token. The old token stops authenticating after the grace
period; its raw secret is never stored. A recognized previous token outside
that period is reported as superseded. The HTTP adapter treats the request as
unauthenticated without clearing the cookie, so a delayed response cannot erase
a newer browser session.

Logout with either the current token or a previous token still within its grace
period deletes the whole session. Password recovery likewise deletes session
rows, immediately invalidating both token hashes.

Local login checks the current password and creates the session in one
transaction holding a shared credential row lock. Recovery updates that same
row before revoking sessions: it either invalidates the password before login
checks it or revokes the session created by the preceding login.
