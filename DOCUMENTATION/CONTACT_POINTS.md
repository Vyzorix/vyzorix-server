# Contact Points

A contact point is a named destination where notifications go. Configure it once
— email, a webhook, a Slack channel, a PagerDuty service or an Opsgenie team —
and every alert and system message in the organization can be delivered there.

If [alerting](ALERTING.md) decides *when* to speak up, contact points decide
*where* the words land. Notification policies decide which points are used for a
given alert.

---

## What a contact point is

An org-scoped record: a name, a channel type, and the configuration that channel
needs. Every field is validated on save, so a broken destination fails at
creation time rather than silently at 3am when the alert fires.

| Field | Meaning |
|:------|:--------|
| `name` | Human label, unique within the org. |
| `channel` | `email`, `webhook`, `slack`, `pagerduty`, or `opsgenie`. |
| `config` | Channel-specific settings (see below). |
| `secret` | Optional write-only credential. The API returns only whether one is set. |
| `template_id` | Optional template selector for the message body. |
| `enabled` | Disabled points are skipped by the dispatcher. |

### Channel types

**Email** — needs a `to` address.

```json
{ "channel": "email", "config": { "to": "oncall@example.com" } }
```

**Webhook** — needs a `url`. The URL must be HTTPS, or `http://localhost` for
local development; plain `http://` to a public host is rejected. Set `secret` to
sign each request (HMAC), and set `ALLOW_PRIVATE_WEBHOOKS=true` to allow private
or loopback addresses in development.

```json
{ "channel": "webhook", "config": { "url": "https://hooks.example.com/vyzorix" }, "secret": "signing-key" }
```

**Slack** — needs a Slack incoming-webhook URL. The URL must start with
`https://hooks.slack.com/`. Messages are rendered from Block Kit templates
(`vyzorix_slack_templates.go`); `template_id` selects one, empty uses the
default.

```json
{ "channel": "slack", "config": { "webhook": "https://hooks.slack.com/services/…" } }
```

**PagerDuty** — a contact point names **members**, not a key. Each member links
their own PagerDuty account with OAuth in Profile → Notifications → PagerDuty,
then chooses the service that should receive incidents. The contact point stores
the member list:

```json
{ "channel": "pagerduty", "config": { "members": "[\"user-id-1\",\"user-id-2\"]" } }
```

An incident is created per member on that member's chosen service, and the
resolve transition closes the same incident. There is no routing-key path.

**Opsgenie** — a contact point names members whose own Opsgenie API key was
verified with `/v2/whoami` when they connected it. The contact point stores the
member list:

```json
{ "channel": "opsgenie", "config": { "members": "[\"user-id-1\"]" } }
```

PagerDuty and Opsgenie contact points must name at least one member; a member
must connect their account first. The member endpoints are
`GET /v1/notifications/providers`, `POST/DELETE /v1/notifications/providers/:provider`,
`GET .../:provider/members`, and the PagerDuty OAuth/service endpoints described
in [Alerting](ALERTING.md).

---

## How a message is delivered

When something needs to notify — a rule firing or resolving — the notification
policy router chooses the destinations:

- **No enabled policies:** every enabled contact point in the organization
  receives the message (the legacy behaviour).
- **Policies exist:** the first matching policy wins and only its contact points
  (or its escalation policy) receive the message. A policy set with no match
  deliberately drops the notification.

For each selected point the dispatcher:

1. Picks the channel implementation for the point's type.
2. Renders the message for that channel (Slack gets Block Kit, email gets subject
   plus body, webhooks get the raw JSON payload, PagerDuty/Opsgenie get their
   provider payload).
3. Sends it with a timeout so one slow destination cannot stall the rest.
4. **Records the attempt.** Every delivery — success or failure — is written to
   the delivery log with its status, channel, timestamp, and error text.

One destination failing does not stop the others. Each failure is visible in the
point's delivery history and in the contact-point list (`last_delivery_*`).

---

## Channel availability

`GET /v1/auth/me/notifications/channels` reports, per channel, whether this
server can actually deliver (`available` plus a `reason` when it cannot). It is
account-scoped, not org-scoped, because the credentials behind email/webhook are
instance-wide. The contact-point list also carries `email_available`.

---

## Testing a destination

Before you trust a contact point, send it a real message:

```
POST /v1/notifications/contact-points/:id/test
```

The server dispatches a test message through the point's channel and returns
`sent`/`tested_at`, or the error the channel produced. Test messages carry
`contact-point:<id>` as their dedup key, so a PagerDuty test opens an incident
that is never resolved by a later alert.

---

## Delivery history

Every attempt is kept (the 50 most recent per point):

```
GET /v1/notifications/contact-points/:id/deliveries
```

Each entry carries `id`, `channel`, `status`, `error` and `created_at`. It is an
audit trail for "did we actually notify anyone?" — useful when a rule fired and
nobody noticed.

---

## Managing contact points over REST

All routes live under `/v1/notifications/contact-points` and require organization
context.

| Method | Path | Does |
|:-------|:-----|:-----|
| `GET` | `/v1/notifications/contact-points` | List the org's points. |
| `POST` | `/v1/notifications/contact-points` | Create a point. |
| `GET` | `/v1/notifications/contact-points/:id` | Read one point. |
| `PATCH` | `/v1/notifications/contact-points/:id` | Update a point. |
| `DELETE` | `/v1/notifications/contact-points/:id` | Delete a point. |
| `POST` | `/v1/notifications/contact-points/:id/test` | Send a test message. |
| `GET` | `/v1/notifications/contact-points/:id/deliveries` | Read the delivery log. |

Contact points are organisation settings, not a notification resource: reading
needs `settings.read`; writing and testing need `settings.write`, scoped to
`org:*`. A `PATCH` that omits `secret` (or sends it empty) keeps the stored one.

---

## What delivers through a contact point

- **Alert transitions** — firing and resolved transitions routed by the
  notification policies.
- **Escalation steps** — later steps of an escalation policy send to their own
  contact points or to the current on-call person by email.
- **System messages** — any server-side event that needs to reach a human uses
  the same dispatcher, so there is one delivery path, one delivery log, and one
  place to configure destinations.

A rule can still carry its own `webhook_url` for a one-off destination, but the
intended shape is: configure contact points once, route with policies, and let
rules reference the organisation's set.
