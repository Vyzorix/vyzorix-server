# Chat contract

Status: authoritative target register for organisation chat. A target is not
shipped until it is enforced server-side and has a test. Anything not listed here
is not supported, and the API must not expose a control for an unenforced target.

## 1. What this is, and what it is not

This is an **organisation-scoped coordination surface**, not a general-purpose
chat app.

A conversation always has a subject:

- **Direct message (DM)**: one member talking to one other member.
- **Device thread**: a conversation about one device.
- **Incident thread**: a conversation about one alert/incident.

There is no channel directory, no "create a room", and no browsing conversations
you are not part of. The subject is the anchor: the thread is opened from the
device page, the alert page, or the person's profile. This keeps permissions,
privacy, retention and data-subject requests tractable.

A future group-channel feature is a separate contract (see Non-goals).

## 2. Principles

1. **The subject owns the conversation.** Membership and visibility are derived
   from the device, incident or person the conversation is about, then narrowed
   by explicit membership and contact controls.
2. **Privacy is the default.** Administrators do not read message content. They
   see metadata (who, when, which subject) and can act on abuse reports. Any
   future content-access path needs a reason, a fresh step-up, an audited
   unmask and an access-transparency event for the participants.
3. **Messages are personal data.** Retention, DSAR export and erasure cover
   message bodies, edits and receipts.
4. **Real-time is a transport, not a source of truth.** Every event is also
   readable over REST; a reconnect catches up from a cursor.
5. **Sends are idempotent.** A retried send carries a client message ID and
   returns the original message instead of creating a duplicate.
6. **Notifications fail open.** If DND or quiet-hours cannot be read, deliver.
   Critical events bypass both. Direct messages never enter a digest.
7. **No silent surveillance.** Read receipts and typing indicators are visible
   features with a documented scope; they are not used to build presence
   analytics for administrators.
8. **Guests are out of scope in v1.** A guest has no member directory and no
   chat surface. Admin-to-guest messaging remains the existing contact endpoint.

## 3. Actors

- **Member**: an active organisation member with `chat.read`/`chat.write`.
- **Admin**: organisation role `admin` or `super_admin`. Admins get metadata and
  moderation tools, not content.
- **Subject**: the person, device or incident the conversation is about.
- **Guest**: a contractor-style membership. No chat in v1.
- **System**: writes system messages (member added, device retired, incident
  closed).

## 4. Targets

| # | Target | Behaviour | Phase |
|:--|:--|:--|:--|
| 1 | Conversation model | `dm`, `device` and `incident` conversations with an explicit subject ID. One device thread per device; one incident thread per incident; one DM pair per two members. | 1 |
| 2 | Membership and visibility | A member may read a conversation only if they are a member of it **and** can still see the subject. Device threads inherit device visibility (including personal-device rules). Incident threads inherit incident visibility. | 1 |
| 3 | Messages | Text messages with a 4,000-character cap. Send, list (cursor pagination), edit and soft-delete. Edits keep an edit timestamp; deletes leave a tombstone. | 1 |
| 4 | Idempotent send | A client message ID is unique per sender per conversation; a retry returns the stored message. | 1 |
| 5 | Read receipts | Per participant `delivered_at` and `read_at` on the latest read message; unread counts per conversation. | 1 |
| 6 | Mentions | `@handle` in a message resolves through the existing member handle registry. A mentioned member is notified subject to their mention policy and DND. | 1 |
| 7 | Real-time | WebSocket events for message created/edited/deleted, receipt updated and typing. REST catch-up by cursor. | 1 |
| 8 | Notifications | In-app immediately; push/email when the recipient is offline and the channel allows it. Direct messages never digest. A quiet window suppresses interrupting channels but not the in-app record. | 1 |
| 9 | Presence and DND | Conversation headers show a member's custom status/DND state, not a raw last-seen time. Invisible members appear offline. | 2 |
| 10 | Typing indicators | Ephemeral typing events, 5-second expiry, never persisted. A member can disable sending their own typing state. | 2 |
| 11 | Reactions | A small fixed emoji set per message, one per member per emoji. Reactions are included in the DSAR export. | 2 |
| 12 | Replies and quotes | A message may quote one earlier message in the same conversation. The quote shows author and a short excerpt; a deleted parent renders as "message deleted". | 2 |
| 13 | Pinned messages | Members with write access may pin/unpin up to 20 messages per conversation. Pins survive edits; a deleted pin is removed. | 2 |
| 14 | Scoped search | Search within one conversation, or across the caller's conversations, over message bodies. Results respect membership and deletion. No global tenant-wide content search for non-admins. | 3 |
| 15 | Quick actions and cards | A message may embed a typed card: device reference, alert reference, command result or telemetry snapshot. A card is a reference plus a server-rendered snapshot; it never embeds secret values. | 2 |
| 16 | Handoff actions | "Assign to me", "hand off" and "create incident" are explicit actions on a device/incident thread, each producing a system message and an audit event. | 3 |
| 17 | Moderation: report and block | A member may report a message and block another member. A block stops new DMs and mentions in both directions. An admin queue lists reports with metadata and the reported message only for the reporter and the moderator. | 3 |
| 18 | Retention | `chat_retention_days` per organisation (default 365; 0 keeps indefinitely). A sweep deletes aged messages, edits, reactions and receipts. `chat_legal_hold` suspends deletion. | 3 |
| 19 | DSAR export | A member's DSAR bundle includes their conversations, messages, edits, reactions and receipts. | 3 |
| 20 | Erasure | Account erasure deletes the member's messages or replaces their body with a tombstone, removes receipts/reactions, and pseudonymises any remaining attribution. A conversation with only one participant left is archived. | 3 |
| 21 | Admin metadata | Admins may list conversations and see participant IDs, subject, message counts and last activity. They may not read bodies. Any future content access is target 22. | 3 |
| 22 | Audited content access | Not in v1. If added: reason ≥ 8 characters, forced step-up, 30-minute cap, one access event per read, and a participant notification. | — |
| 23 | Guest policy | Guests cannot use chat in v1. A guest recipient of a DM is refused by the contact endpoint, not by a hidden chat rule. | 1 |
| 24 | Rate limits and abuse | Per-member send limits, per-conversation limits, body size cap, mention cap (10 per message) and a report rate limit. A refused send is 429/400 with a stable code. | 1 |
| 25 | Audit events | Conversation created/archived, member added/removed, message reported, block added/removed, retention sweep, legal hold change. Message bodies are never written to the audit trail. | 1 |
| 26 | Accessibility and mobile | Keyboard navigation, screen-reader labels, visible focus, reduced-motion support, a mobile conversation list/thread split and a safe-area-aware composer. | 2 |
| 27 | Unread and badges | Per-conversation unread count and a total badge in the app shell. Opening a conversation marks it read at the newest visible message. | 1 |
| 28 | Empty, loading and error states | Every surface has a deliberate empty state, skeleton, retry and offline state. A failed send stays in the composer with a retry action. | 2 |
| 29 | Message draft | The composer keeps an unsent draft per conversation on the device. Drafts are local only and never leave the browser. | 2 |
| 30 | Deep links | A conversation is addressable at `/app/chat/:conversationId`; a device/incident link opens the thread and highlights the subject. | 2 |

## 5. Data model

All tables are organisation-scoped and use millisecond timestamps.

### `chat_conversations`

| Column | Type | Meaning |
|:--|:--|:--|
| `id` | text PK | Conversation ID. |
| `org_id` | text | Tenant. |
| `kind` | text | `dm`, `device`, `incident`. |
| `subject_id` | text | Device ID, incident ID, or the other member's user ID for a DM. |
| `title` | text | Display title; for a device/incident it is a snapshot of the subject label. |
| `created_by` | text | Member who opened it. |
| `created_at` | int64 | Creation time. |
| `archived_at` | int64 nullable | Set when the subject is gone or the last participant leaves. |
| `last_message_at` | int64 | Sort key for the conversation list. |
| `message_count` | int | Denormalised count for admin metadata. |

Unique keys:

- `(org_id, kind, subject_id)` for `device` and `incident`.
- `(org_id, least(user_a,user_b), greatest(user_a,user_b))` for `dm`.

### `chat_participants`

| Column | Type | Meaning |
|:--|:--|:--|
| `conversation_id` | text | FK, cascade delete. |
| `user_id` | text | Member. |
| `role` | text | `member` or `system`. |
| `joined_at` | int64 | When added. |
| `last_read_message_id` | text nullable | Read cursor. |
| `last_read_at` | int64 nullable | Read timestamp. |
| `muted` | bool | Member-level mute for this conversation. |
| `typing_enabled` | bool | Whether this member broadcasts typing. |

Primary key `(conversation_id, user_id)`.

### `chat_messages`

| Column | Type | Meaning |
|:--|:--|:--|
| `id` | text PK | Message ID. |
| `conversation_id` | text | FK, cascade delete. |
| `sender_id` | text | Author, or empty for a system message. |
| `client_message_id` | text nullable | Idempotency key from the client. |
| `kind` | text | `text`, `system`, `card`. |
| `body` | text | Plain text body, max 4,000 characters. |
| `card_json` | text nullable | Typed card payload for `card` messages. |
| `reply_to_id` | text nullable | Quoted message. |
| `created_at` | int64 | Send time. |
| `edited_at` | int64 nullable | Last edit. |
| `deleted_at` | int64 nullable | Soft delete. |
| `deleted_by` | text nullable | Author or moderator. |

Unique `(conversation_id, sender_id, client_message_id)` where `client_message_id`
is not null.

### `chat_receipts`

| Column | Type | Meaning |
|:--|:--|:--|
| `message_id` | text | FK, cascade delete. |
| `user_id` | text | Recipient. |
| `delivered_at` | int64 nullable | Device/connection acknowledged. |
| `read_at` | int64 nullable | Conversation opened at or after the message. |

Primary key `(message_id, user_id)`. Only non-sender participants get rows.

### `chat_reactions`

| Column | Type | Meaning |
|:--|:--|:--|
| `message_id` | text | FK, cascade delete. |
| `user_id` | text | Reactor. |
| `emoji` | text | One of a fixed allow-list. |
| `created_at` | int64 | Reaction time. |

Primary key `(message_id, user_id, emoji)`.

### `chat_pins`

| Column | Type | Meaning |
|:--|:--|:--|
| `conversation_id` | text | FK, cascade delete. |
| `message_id` | text | FK, cascade delete. |
| `pinned_by` | text | Member. |
| `pinned_at` | int64 | Pin time. |

Primary key `(conversation_id, message_id)`. Maximum 20 per conversation.

### `chat_blocks`

| Column | Type | Meaning |
|:--|:--|:--|
| `org_id` | text | Tenant. |
| `blocker_id` | text | Member who blocked. |
| `blocked_id` | text | Member who is blocked. |
| `created_at` | int64 | Block time. |

Primary key `(org_id, blocker_id, blocked_id)`.

### `chat_reports`

| Column | Type | Meaning |
|:--|:--|:--|
| `id` | text PK | Report ID. |
| `org_id` | text | Tenant. |
| `conversation_id` | text | Conversation. |
| `message_id` | text | Reported message. |
| `reporter_id` | text | Reporter. |
| `reason` | text | Free text, max 500 characters. |
| `status` | text | `open`, `resolved`, `dismissed`. |
| `resolved_by` | text nullable | Admin. |
| `resolution` | text | Admin note. |
| `created_at` | int64 | Report time. |
| `resolved_at` | int64 nullable | Resolution time. |

### `chat_retention`

Policy lives in `organization_policy`:

| Key | Type | Default | Meaning |
|:--|:--|:--|:--|
| `chat_retention_days` | int | 365 | Days to keep messages. 0 keeps indefinitely. |
| `chat_legal_hold` | bool | false | Suspend chat deletion and edit-history pruning. |
| `chat_max_message_length` | int | 4000 | Per-message body cap. |
| `chat_typing_enabled` | bool | true | Organisation switch for typing indicators. |

## 6. API

All routes are under `/v1`, require an authenticated member, and are scoped to the
caller's organisation.

### Conversations

| Method | Path | Purpose |
|:--|:--|:--|
| `GET` | `/v1/chat/conversations` | List the caller's conversations, newest first, with unread counts. |
| `POST` | `/v1/chat/conversations` | Open or return a `dm`, `device` or `incident` conversation. Body: `{kind, subject_id}`. |
| `GET` | `/v1/chat/conversations/:id` | Conversation metadata, participants and the caller's read cursor. |
| `POST` | `/v1/chat/conversations/:id/read` | Mark read up to a message ID. |
| `POST` | `/v1/chat/conversations/:id/archive` | Archive a conversation (subject owner or admin). |

### Messages

| Method | Path | Purpose |
|:--|:--|:--|
| `GET` | `/v1/chat/conversations/:id/messages?before=&after=&limit=` | Cursor-paginated history. |
| `POST` | `/v1/chat/conversations/:id/messages` | Send a message. Body: `{client_message_id, body, reply_to_id?, card?}`. |
| `PATCH` | `/v1/chat/messages/:messageId` | Edit the caller's own message. |
| `DELETE` | `/v1/chat/messages/:messageId` | Soft-delete the caller's own message. |
| `POST` | `/v1/chat/messages/:messageId/reactions` | Add a reaction. |
| `DELETE` | `/v1/chat/messages/:messageId/reactions/:emoji` | Remove a reaction. |
| `POST` | `/v1/chat/conversations/:id/pins` | Pin a message. |
| `DELETE` | `/v1/chat/conversations/:id/pins/:messageId` | Unpin. |

### Discovery and moderation

| Method | Path | Purpose |
|:--|:--|:--|
| `GET` | `/v1/chat/conversations/:id/search?q=` | Search one conversation. |
| `GET` | `/v1/chat/search?q=` | Search the caller's conversations. |
| `POST` | `/v1/chat/messages/:messageId/report` | Report a message. |
| `POST` | `/v1/chat/blocks/:userId` | Block a member. |
| `DELETE` | `/v1/chat/blocks/:userId` | Unblock. |
| `GET` | `/v1/organizations/:id/chat/reports` | Admin report queue (metadata and reported message). |
| `POST` | `/v1/organizations/:id/chat/reports/:reportId/resolve` | Resolve or dismiss a report. |

### Response rules

- A conversation the caller cannot see is a **404**, never a 403, so the
  existence of a personal-device thread is not confirmed.
- A send to a blocked or disallowed DM is a **403** with a stable code.
- A send that exceeds the rate limit is **429** with `retry_after_seconds`.
- A send with a duplicate `client_message_id` returns the original message and
  **200**, not a second row.
- Message bodies are never returned for a conversation the caller has left,
  unless the caller is an admin acting on a report (target 17).

## 7. WebSocket events

The existing dashboard socket carries chat events for the caller's
conversations. Events are advisory: the client must still fetch on reconnect.

| Event | Payload |
|:--|:--|
| `chat.message_created` | conversation ID, message, sender, unread delta |
| `chat.message_edited` | message ID, conversation ID, body, edited_at |
| `chat.message_deleted` | message ID, conversation ID, deleted_at |
| `chat.receipt_updated` | conversation ID, user ID, delivered_at, read_at |
| `chat.typing` | conversation ID, user ID, expires_at |
| `chat.reaction_updated` | message ID, conversation ID, emoji, user ID, added |
| `chat.conversation_updated` | conversation ID, last_message_at, archived_at |

Typing events are ephemeral, at most one per member per 3 seconds, and never
persisted. A member with `typing_enabled=false` sends none.

## 8. UI surfaces

### `/app/chat`

Two-pane layout on desktop, list/thread split on mobile:

- **Conversation list**: DMs, device threads and incident threads the caller is
  in, newest first, with unread badges, subject icon, last-message preview and a
  DND/presence dot.
- **Thread header**: subject name, participants, status chip (device online,
  incident open, member DND), pin count, search and mute.
- **Message list**: day separators, grouped messages, own/other alignment,
  edited marker, tombstone for deleted messages, quoted reply, reactions, read
  receipts on the newest own message, "new messages" divider.
- **Composer**: multiline text, `@` autocomplete, emoji picker, attach-card
  menu (device, alert, command result), send button, keyboard shortcut, draft
  indicator and a retry state for a failed send.
- **Pinned strip**: collapsible list of pinned messages.
- **Empty states**: "No conversations yet — open a device or an alert and start
  a thread", "This thread is read-only because the device is archived", "You
  blocked this member. Unblock to message them."
- **Error states**: offline banner with queued sends, 404 for a lost subject,
  429 with a countdown, 403 for a blocked DM.

### Entry points

- Device detail → **Discuss** opens the device thread.
- Alert/incident detail → **Discuss** opens the incident thread.
- Member profile → **Message** opens the DM.
- App shell → **Messages** with a total unread badge.

## 9. Permissions

| Action | Member | Admin | Guest |
|:--|:--|:--|:--|
| Read a conversation they are in | yes | yes | no |
| Read a conversation they are not in | no | metadata only | no |
| Send a message | yes | yes | no |
| Edit/delete own message | yes | yes | no |
| Delete another member's message | no | no (report path only) | no |
| Pin a message | yes | yes | no |
| Report a message | yes | yes | no |
| Read the report queue | no | yes | no |
| Read message bodies as an admin | no | no | no |
| Read message bodies as a moderator | no | reported message only | no |
| Create a device/incident thread | if they can see the subject | yes | no |
| Create a DM | if contact policy permits | yes | no |

## 10. Privacy and data lifecycle

- A device thread is only visible to members who can see the device. A personal
  device remains hidden from non-owner non-admins; the thread is a 404 for them.
- An incident thread follows the incident's visibility. If the incident is
  restricted, the thread is too.
- A DM is gated by the recipient's `dm_policy`, `allow_list` and any block.
- Invisibility hides a member from non-admin members in the participant list,
  but does not hide the fact that a conversation exists from the participants.
- A member who leaves the organisation loses access immediately; their messages
  remain attributed to their pseudonym after offboarding.
- `chat_retention_days` deletes aged messages, receipts, reactions and edits.
  `chat_legal_hold` suspends the sweep and logs that it did.
- DSAR export includes conversations, message bodies, edits, reactions,
  receipts and reports the member filed.
- Account erasure deletes or tombstones the member's messages, removes their
  receipts/reactions, pseudonymises attribution and archives one-participant
  conversations. The archive is audited.
- Admin metadata reads (conversation list, counts, last activity) are audited as
  `chat_metadata_viewed` only when they cross tenant boundaries or target a
  personal-device thread.

## 11. Notifications

- A new message records an in-app notification immediately.
- Push/email are sent only when the recipient is offline and the channel is
  enabled. A member with the conversation muted gets no interrupting channel.
- A direct message is never batched into a digest.
- A mention is gated by the recipient's mention policy and DND. A muted
  conversation suppresses the mention's interrupting channels but not the
  in-app record.
- A failed DND lookup delivers: notifications fail open.
- Critical system messages (device offline, incident opened) bypass DND.

## 12. Edge cases

| Case | Rule |
|:--|:--|
| Duplicate send | Same `client_message_id` returns the stored message, 200. |
| Send while offline | Client queues; server assigns the real timestamp on arrival. |
| Edit after the recipient read | Recipient sees an "edited" marker; read receipts stay. |
| Delete after the recipient read | Tombstone "message deleted"; receipts remain. |
| Deleted device/incident | Thread becomes read-only and is archived; no new messages. |
| Member removed | Loses access; their messages stay with pseudonymised attribution. |
| Block | New DMs and mentions are refused both ways; existing thread is read-only. |
| Personal device | Thread is a 404 for non-owner non-admins. |
| Guest | No chat surface; contact endpoint refuses a guest recipient. |
| Mention of a member not in the thread | The member is not added automatically; the mention is ignored and the sender sees "not in this conversation". |
| Large thread | Cursor pagination, 50 messages per page, newest first by default. |
| Search | Only the caller's conversations; deleted messages excluded. |
| Legal hold | Retention sweep skips chat and logs that it did. |
| Cross-tenant ID | 404, never a leak of another tenant's conversation. |

## 13. Non-goals for v1

- No general channel directory or free-form room creation.
- No attachments, voice notes, video or image uploads.
- No end-to-end encryption. Messages are encrypted at rest by the database and
  are readable by the server for DSAR and abuse handling.
- No bots, webhooks or slash commands.
- No AI summarisation or translation.
- No read receipts for guests (guests have no chat).
- No admin content access. A future audited path is target 22.

## 14. Delivery phases

- **Phase 1 (server):** targets 1–8, 23–25, 27. Schema, REST, WS, notifications,
  idempotency, receipts, mentions, audit and rate limits.
- **Phase 2 (client):** targets 9, 10, 12, 26, 28–30. Chat page, thread view,
  composer, presence/DND, replies, drafts, deep links, accessibility and mobile.
- **Phase 3 (delight + safety):** targets 11, 13–17, 21. Reactions, pins, search,
  cards, handoffs, reports/blocks and the admin metadata/report queue.
- **Phase 4 (lifecycle):** targets 18–20. Retention, DSAR and erasure.

## 15. Acceptance tests

Every target needs a test. At minimum:

- A DM cannot be created against a member who refuses DMs.
- A device thread is a 404 for a member who cannot see the personal device.
- A duplicate `client_message_id` creates one row.
- A member cannot read another tenant's conversation.
- A read receipt is recorded for the recipient, never the sender.
- A mention of a member outside the thread does not add them.
- A blocked member's send is refused and the block is symmetric.
- A retention sweep deletes aged messages but not a legal-hold conversation.
- A DSAR bundle contains the member's message bodies and receipts.
- An account erasure removes the member's messages or tombstones them and
  archives a one-participant conversation.
- An admin metadata read does not return a message body.
- A guest receives 403 on every chat route.

## 16. Metrics

- Messages sent, delivered and read per day.
- Median time to first reply on a device/incident thread.
- Unread conversations older than 24 hours.
- Report rate and resolution time.
- Retention sweep deletions and legal-hold skips.
- WebSocket reconnect catch-up count.
