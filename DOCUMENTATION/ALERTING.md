# Alerting

Vyzorix watches your estate and tells you when something goes wrong. A rule is an
org-scoped definition — "more than ten devices offline", "CPU above 90% for five
minutes", "the command success rate is burning its SLO budget" — and the server
evaluates it on a fixed cadence. When the condition holds long enough, the rule
fires; when it clears, it resolves. Every transition is recorded, routed through
your notification policies, and delivered through your contact points.

This document describes the alerting surface as it exists now: threshold and SLO
rules, instances, silences, acknowledgement, assignment, notification policies,
escalation policies, on-call schedules and the PagerDuty/Opsgenie channels.

---

## What a rule is

A rule belongs to one organization, and only that organization's devices are
measured against it.

| Field | Meaning |
|:------|:--------|
| `name` | Human label for the rule. |
| `metric` | What to measure (see the metric table). |
| `condition` | Comparator: `gt`, `gte`, `lt`, or `lte`. |
| `threshold` | The number the measurement is compared against. |
| `for_seconds` | How long the breach must hold before firing. Zero fires on the first breach. |
| `notify_interval_seconds` | Minimum gap between repeat notifications while firing. Zero notifies on transitions only. |
| `on_no_data` | When the metric has no signal: `ignore`, `no_data`, or `resolve`. |
| `on_error` | When the metric query fails: `ignore`, `error`, or `resolve`. |
| `severity` | `info`, `warning` (default), or `critical`. First-class metadata and the primary routing matcher. |
| `labels` | Static key/value metadata merged into every instance (at most 32 entries). |
| `annotations` | Free-form documentation attached to the rule (at most 32 entries). |
| `group_by` | Fan-out: `auto` (default), `estate`, `device_class`, or `device_id`. |
| `kind` | `threshold` (default) or `slo`. |
| `slo_target`, `slo_window_seconds`, `slo_short_window_seconds`, `slo_long_window_seconds` | SLO rule settings (see below). |
| `webhook_url` | Optional single webhook destination, kept for simple setups. |
| `enabled` | Disabled rules are stored but never evaluated. |

### Metrics

| Group | Metrics | Default fan-out |
|:------|:--------|:----------------|
| Estate health | `device_offline_count`, `device_offline_percent` | `device_class`, plus an estate-wide aggregate |
| Commands | `command_failure_rate` | Estate-wide |
| Device telemetry | `device_cpu_percent`, `device_memory_percent`, `device_app_heap_percent`, `device_battery_percent`, `device_battery_temp`, `device_network_utilization_percent`, `device_network_rx_kbps`, `device_network_tx_kbps`, `device_container_rx_kbps`, `device_container_tx_kbps`, `device_risk_score`, `device_thermal_status`, `device_thermal_headroom`, `device_storage_free_percent`, `device_storage_emulated_free_percent`, `device_gc_time_ms`, `device_pss_bytes`, `device_thread_count`, `device_wifi_rssi_dbm` | `device_id` |
| SLO | `command_success_rate`, `device_reporting_rate` | Estate-wide |

The offline metrics are point-in-time: they read the current `online` flag on
each device. `command_failure_rate` is windowed; the window defaults to one hour
and is configurable with `ALERT_METRIC_WINDOW_SECONDS`. A window with no commands
reports *no data*, not a misleading zero. Telemetry metrics are read from each
device's latest sample, so the estate series is an aggregate of the latest
values, not a time average.

### SLO rules

An SLO rule measures an SLI (a percentage, 0–100) against `slo_target`. Instead of
comparing the raw value to the threshold, the evaluator computes the **burn
rate**:

```
burn = (100 - sli) / (100 - target)
```

for both the short and long window, and feeds `min(short, long)` into the normal
state machine. A burn rate above `threshold` (typically `1`) is a breach, so
`for_seconds`, silences, policies and escalation all behave exactly as they do
for a threshold rule. `slo_short_window_seconds` must not exceed
`slo_long_window_seconds`, which must not exceed `slo_window_seconds`. The
preview endpoint returns two series labelled `window=short` and `window=long`.

---

## States, instances, and silences

Every rule has one **instance** per labeled series. Instances are keyed by a
deterministic hash of their labels, so the same labels always land on the same
instance across ticks; a rule with no labels collapses to one estate-wide
instance.

```
              breach           for_seconds elapsed
  inactive ──────────▶ pending ──────────────────▶ firing
     ▲                    │                          │
     │   cleared          │  cleared                 │  cleared
     └────────────────────┴──────────────────────────┘

  any state ──▶ no_data     (on_no_data = no_data, metric went quiet)
  any state ──▶ error       (on_error = error, metric query failed)
  no_data/error ──▶ inactive (on_no_data / on_error = resolve, or the metric returns)
```

- **inactive** — the condition is not breached.
- **pending** — breached, but not yet for `for_seconds`. This stops one noisy
  sample from paging anyone.
- **firing** — the condition held long enough. The alert is live.
- **no_data** — the metric produced no signal and the rule asked to be told.
- **error** — the metric query failed and the rule asked to be told.

`ignore` leaves the instance where it was. `resolve` treats the missing or failed
signal as recovered and returns the instance to inactive.

Each instance also carries `acknowledged_at` / `acknowledged_by` and
`assigned_at` / `assigned_to`. Acknowledging marks that a human has seen it;
assignment names an owner. Neither changes the state machine.

### Silences

A silence suppresses delivery for one rule and one instance (`rule_id` plus the
instance's labels hash) between `starts_at` and `ends_at`. It records a reason
and the creator. Silenced instances still evaluate and still record history; they
just do not notify. A rule-level silence (`POST /alerts/rules/:id/silence` with
no labels) applies to every instance of that rule.

---

## What happens when a rule fires

A transition is the interesting moment. The server:

1. **Records history.** Every `from → to` transition is written with the observed
   value, severity, labels and a reason. The instance table holds only current
   state; history is the audit trail and can be exported as CSV.
2. **Notifies through policies.** The notification is routed (see below) and
   dispatched to the selected contact points. Firing and resolved transitions are
   delivered; repeat notifications respect `notify_interval_seconds`.
3. **Starts or cancels escalation.** A matched policy with an
   `escalation_policy_id` starts the escalation chain on firing and cancels any
   pending steps on resolve.
4. **Pushes to the live channel.** The transition is published to
   `stream/<org>/alerts`, so subscribed dashboards update immediately. See
   [Live Channels](LIVE_CHANNELS.md).
5. **Drops an annotation.** The evaluator can place a marker on the estate
   timeline for the transition. See [Annotations](ANNOTATIONS.md).

---

## Notification policies

A notification policy decides *where* an alert goes. Policies are ordered; the
**first enabled match wins**.

A policy matches when all of these hold:

- `rule_id` is empty (any rule) or equals the firing rule;
- `severities` is empty (any severity) or contains the rule's severity;
- every entry in `match_labels` equals the instance's merged labels
  (rule labels overlaid with instance labels).

If an organisation has **no enabled policies**, the legacy behaviour is kept:
every enabled contact point receives the notification. If policies exist and
none match, the notification is deliberately dropped — a scoped policy set can
silence noise without leaking it to every destination.

A matched policy either:

- names `contact_point_ids` — the notification is fanned out to those contact
  points; or
- names an `escalation_policy_id` — the escalation chain starts instead.

Policy writes invalidate the router cache (5s TTL), so a change takes effect on
the next notification.

---

## Escalation policies and on-call

An **escalation policy** is an ordered list of steps. Each step has a relative
`delay_seconds` and either contact point IDs or an on-call `schedule_id`.

- Step 0 is sent immediately when the chain starts.
- Later steps are queued as rows with a `due_at`; the alert evaluation worker
  sends them once the delay elapses.
- A resolve cancels every pending step for that rule + instance.
- An on-call step resolves the current shift at send time and emails the person
  on call.

An **on-call schedule** stores shifts (user id/name/email plus start/end) and a
timezone. `CurrentShift(at)` decides who is on call.

---

## Evaluation

Evaluation runs as the `alert-evaluation` background service (see
[Service Lifecycle](SERVICE_LIFECYCLE.md)). It ticks every
`ALERT_EVAL_INTERVAL_SECONDS` (default 60s) with a random first-tick jitter, and
evaluates every enabled rule in every organisation. The worker holds the server
lock, so only one instance evaluates at a time — rules are never double-fired.
Each tick also advances due escalation steps.

The preview endpoint evaluates a rule definition without saving it and returns
the current series, whether each series breached, and any query error. Use it to
check a threshold before you trust it in the loop.

---

## REST surface

All alert routes live under `/v1/alerts` and require organisation context. Reads
need `alerts.read`; writes need `alerts.write`, both at `org:*`.

| Method | Path | Does |
|:-------|:-----|:-----|
| `GET` | `/v1/alerts/rules` | List the org's rules (with instance counts and state counts). |
| `POST` | `/v1/alerts/rules` | Create a rule. |
| `GET` | `/v1/alerts/rules/:id` | Read one rule. |
| `PATCH` | `/v1/alerts/rules/:id` | Update a rule. |
| `DELETE` | `/v1/alerts/rules/:id` | Delete a rule. |
| `POST` | `/v1/alerts/rules/:id/evaluate` | Evaluate a rule now. |
| `POST` | `/v1/alerts/preview` | Evaluate an unsaved definition and return its series. |
| `GET` | `/v1/alerts/summary` | Counts by state, silenced/acknowledged, rules enabled/disabled, last evaluation. |
| `GET` | `/v1/alerts/instances` | List instances (`state`, `rule_id`, `label_key`/`label_value`, `device_class`, `search`, `include_inactive`). |
| `GET` | `/v1/alerts/history` | Org-wide transitions (`rule_id`, `from_state`, `to_state`, `start`, `end`, `limit`, `offset`). |
| `GET` | `/v1/alerts/rules/:id/history` | Transitions for one rule. |
| `GET` | `/v1/alerts/history/export` | CSV export (`format=json` for JSON). |
| `POST` | `/v1/alerts/instances/:id/silence` | Silence one instance. |
| `POST` | `/v1/alerts/instances/:id/acknowledge` | Acknowledge an instance. |
| `POST` | `/v1/alerts/instances/:id/assign` | Assign an instance to a user. |
| `DELETE` | `/v1/alerts/instances/:id/assign` | Clear the assignment. |
| `POST` | `/v1/alerts/rules/:id/silence` | Silence a whole rule. |
| `GET` | `/v1/alerts/silences` | List active silences. |
| `DELETE` | `/v1/alerts/silences/:id` | Delete a silence. |

Notification policies and escalation policies are organisation settings, not
alert resources, so they need `settings.read` / `settings.write`:

| Method | Path |
|:-------|:-----|
| `GET/POST` | `/v1/notifications/policies` |
| `GET/PATCH/DELETE` | `/v1/notifications/policies/:id` |
| `GET/POST` | `/v1/oncall/schedules` |
| `GET/PATCH/DELETE` | `/v1/oncall/schedules/:id` |
| `GET/POST` | `/v1/oncall/escalation-policies` |
| `GET/PATCH/DELETE` | `/v1/oncall/escalation-policies/:id` |

Contact points live under `/v1/notifications/contact-points` (also
`settings.read` / `settings.write`). See [Contact Points](CONTACT_POINTS.md) for
the email, webhook, Slack, PagerDuty and Opsgenie channels.

---

## Configuration

| Variable | Default | Meaning |
|:---------|:--------|:--------|
| `ALERT_EVAL_INTERVAL_SECONDS` | `60` | How often the evaluator ticks. |
| `ALERT_METRIC_WINDOW_SECONDS` | `3600` | Observation window for `command_failure_rate`. |
| `ALERT_WEBHOOK_SECRET` | *(empty)* | HMAC secret used to sign outbound alert webhooks. |
| `PAGERDUTY_OAUTH_CLIENT_ID` / `_SECRET` | *(empty)* | Enable the PagerDuty account link. |
| `OPSGENIE_API_URL` | `https://api.opsgenie.com` | Opsgenie endpoint override (EU/test). |

---

## Worked examples

### A threshold rule

You want to know when a class of devices starts dropping off.

```json
POST /v1/alerts/rules
{
  "name": "Warehouse units going offline",
  "metric": "device_offline_count",
  "condition": "gt",
  "threshold": 10,
  "for_seconds": 300,
  "notify_interval_seconds": 3600,
  "severity": "critical",
  "group_by": "device_class",
  "labels": { "team": "warehouse" },
  "on_no_data": "ignore",
  "on_error": "error",
  "enabled": true
}
```

Each minute the evaluator reads the offline count per `device_class`. When the
`warehouse` class crosses ten offline and stays there for five minutes, that
instance goes `pending → firing`, a history event is written, matching
notification policies route it, and `stream/<org>/alerts` gets a frame. If it
drops back under ten, the instance resolves, escalation is cancelled, and the
resolution is delivered.

### An SLO rule

```json
POST /v1/alerts/rules
{
  "name": "Command success SLO",
  "kind": "slo",
  "metric": "command_success_rate",
  "slo_target": 99.5,
  "slo_window_seconds": 3600,
  "slo_short_window_seconds": 300,
  "slo_long_window_seconds": 3600,
  "condition": "gt",
  "threshold": 1,
  "for_seconds": 0,
  "severity": "warning",
  "enabled": true
}
```

The evaluator computes the burn rate for the five-minute and one-hour windows
and evaluates the smaller one. A burn rate above 1 means the error budget is
being spent faster than the target allows.
