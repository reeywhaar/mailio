# API

JSON over HTTP, for the admin interface. Every route but the first six needs an admin's session
cookie; without one it answers `401`. Accounts never sign in here: an admin has a name, not an
address. See [addresses.md](addresses.md).

A body is JSON with `Content-Type: application/json`, or `415`. That requirement is half the
CSRF defense; the `SameSite=Lax` cookie is the other.

| route | does |
| --- | --- |
| `GET /healthz` | `204` when the database answers |
| `POST /api/admin-link/check` | `{token}` → `{expires_at}` for a live link, `404` otherwise |
| `POST /api/admin-link` | `{token, name, password}` → makes an admin or resets one, signs in |
| `POST /api/invitation/check` | `{token}` → `{kind, name, expires_at}` for a live invitation, `404` otherwise: `kind` is `invitation` or `reset`, `name` who it is for, `""` when the page asks for one |
| `POST /api/invitation` | `{token, name, password}` → makes the invited admin, or sets a reset admin's password, and signs in. `name` is read only when the invitation has none; one somebody has is `409` |
| `POST /api/session` | `{name, password}` → signs an admin in |
| `DELETE /api/session` | signs out |
| `GET /api/me` | the signed-in admin |
| `PUT /api/me/password` | `{current, password}` → `204`, the signed-in admin's own, signed out everywhere but here. A wrong `current` is `400` and a refused password, as at sign-in |
| `GET /api/sessions` | where the signed-in admin is signed in, used last first: `{id, current, created_at, last_seen_at, expires_at, ip, device, user_agent}`, `ip` and `user_agent` as of `last_seen_at`, `ip` read as fail2ban reads it, `device` a guess from `user_agent` |
| `DELETE /api/sessions/{id}` | signs out one of them, this one too, whose cookie is cleared; another admin's is `404` |
| `DELETE /api/sessions` | signs out every one but this |
| `GET /api/domains` | every domain, each record with `managed` (false for MX), `status` (`ok`, `missing`, `different`, `several`, `failed`, or null before the first check), `found`, and `error` for a failed one, and the domain's `dns_checked_at` |
| `POST /api/domains` | `{name}` |
| `PATCH /api/domains/{id}` | `{unknown, unknown_account_id, dmarc, spf, relay, max_message_bytes, trash_days, junk_days}`, each optional; `unknown` is the catch-all, `reject`, `drop`, `forward` or `junk`, the last two with `unknown_account_id`; `""`, `0`, or for the days `null` returns one to the default, the days `0` keeping Trash or Junk forever, and `relay` is `"builtin"` or a relay's id. See [addresses.md](addresses.md) |
| `POST /api/domains/{id}/check` | looks up its records now → the domain |
| `DELETE /api/domains/{id}` | `409` while it has accounts |
| `GET /api/accounts` | every account and alias, `kind` saying which, with its credentials and never a password, and the `messages` its mailboxes hold and their `bytes`; an alias's account is its `forward_account_id`, and `send_as_account_id` is the account it sends as, or null |
| `POST /api/accounts` | `{address}` → the account and `password`, its `default` credential's, generated and in this answer only. `{address, alias_of}` → an alias of that account, with no password |
| `PATCH /api/accounts/{id}` | `{incoming, forward_account_id, max_message_bytes, relay, send_as_account_id, trash_days, junk_days}`, each optional: `keep`, `reject`, or `forward` to an account; its own largest message, `0` returning it to its domain's; its own relay, `"builtin"` or a relay's id, `"none"` for an account that only receives, `""` returning it to its domain's; the account whatever it sends leaves as, `""` for itself, and a relay given sends as itself again, so not both; its own trash and junk days, `null` returning them to its domain's. See [addresses.md](addresses.md) |
| `DELETE /api/accounts/{id}/mail` | deletes every message in its mailboxes, which stay → the account |
| `DELETE /api/accounts/{id}` | `409` for an account getting a domain's catch-all, forwarded to, or sent as |
| `POST /api/accounts/{id}/credentials` | `{label, password}` → `{id, label, login, password, …}`, the login newly tagged. An empty password is generated; either way it is in this answer only |
| `PATCH /api/accounts/{id}/credentials/{cid}` | `{label}` → the credential with its new label; its login and password stay |
| `POST /api/accounts/{id}/credentials/{cid}/reset` | `{password}`, empty for a generated one → the same credential and login with the new `password`, in this answer only |
| `DELETE /api/accounts/{id}/credentials/{cid}` | the last may go too |
| `GET /api/mail` | `{host, dns_api, staging, certificate, published, renewed, ports}`; `published` and `renewed` are how publishing the records and renewing the certificate through the DNS API last went, `{at, error}` with a null error for one that worked, or null before the first try. `ports` is `{since, inbound: [{port, seen, own, outside}], outbound, checked_at}`: `seen` when a public address last reached the port, null if none has since `since`; `own`, `outside` and `outbound` the last check, each `{ok, text}`, null before the first |
| `POST /api/ports/check` | checks every mail port now and answers with `ports` as above: `own` is mailio dialing its own name and finding its own certificate, `outside` check-host.net connecting from three places, or Globalping when check-host.net cannot answer, `outbound` port 25 to Gmail's mail server. Takes up to a minute |
| `GET /api/settings` | the defaults: `{unknown, dmarc, spf, relay_id, max_message_bytes, trash_days, junk_days}`, `unknown` being `reject` or `drop`, a null relay being built-in |
| `PUT /api/settings` | the same, all of it; `max_message_bytes`, `trash_days` or `junk_days` left out stays as it is |
| `GET /api/relays` | every relay, by label, without its password: `{…, has_password}` |
| `POST /api/relays` | `{label, host, port, security, username, password}`. `409` for a label taken |
| `PUT /api/relays/{id}` | the same; an empty password keeps the stored one |
| `DELETE /api/relays/{id}` | `409` while it is the default, a domain's or an account's |
| `POST /api/relays/{id}/test` | `{from, to}` → `204`, one test message sent through the relay now, past the queue, or with `builtin` for the id, straight to the recipient's server on 25; signed with the From domain's key when it is a domain here. `400` for an address that is not one, `502 relay_failed` with the relay's or the recipient's server's answer |
| `GET /api/queue` | what is waiting to be sent, a row per recipient, each with its `message_id` and `release_at`, the time a held message goes, or null |
| `DELETE /api/queue/{message_id}` | unschedules a held message, for every recipient, and takes it out of its sender's Scheduled. `409` for one being sent |
| `POST /api/queue/retry` | send the queue now |
| `GET /api/admins` | every admin: `{id, name, created_at, has_password}`; one without a password is locked out, until they use a reset's link |
| `POST /api/admins/{id}/reset` | another admin's password taken away and every session of theirs ended → `201`, the reset as `GET /api/invitations` shows it, and its `link`, replacing an earlier reset. One's own is `400`: it goes through `PUT /api/me/password`, with the current one |
| `GET /api/invitations` | the links that still work, newest first: `{id, kind, name, by, created_at, expires_at}`. `kind` is `invitation` or `reset`; `name` is who it is for, `""` for an invitation whose invitee chooses; `by` is who made it, `""` from the command line |
| `POST /api/invitations` | `{name}`, or `""` for one the invitee chooses → `201`, the invitation and its `link`, which no other answer carries. A name an admin has, or an invitation has, is `409`. The admin is made when the link is used |
| `DELETE /api/invitations/{id}` | ends the link; a reset's admin stays locked out |
| `DELETE /api/admins/{id}` | with their sessions, their reset and the invitations they made; `409` for the last admin with a password |

## A token travels in a body, never a URL

A proxy in front of mailio logs every URL it forwards. Checking an admin link or an invitation is a
`POST` for that reason, though it changes nothing.

## A refusal is a code and a sentence

```json
{ "code": "conflict", "message": "example.org still has accounts. Delete them first." }
```

The code is the contract: `invalid`, `unauthenticated`, `not_found`, `conflict`,
`unsupported_media_type`, `body_too_large`, `rate_limited`, `relay_failed`, `internal`. The sentence is written
for whoever reads it, and nothing may match on it.

## Times are Unix seconds

`created_at`, `last_used_at` and `expires_at` are integers, UTC. The browser shows them in the viewer's zone.
