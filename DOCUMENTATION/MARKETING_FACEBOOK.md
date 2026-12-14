# Marketing — Facebook Page publishing

**Status:** implemented. Console surface: **Marketing → Facebook**
(`/app/marketing/meta/facebook`). Server surface: `/v1/marketing/facebook`.

Vyzorix can publish to a Facebook Page from inside the console: write a post, save
it as a draft, schedule it, or send it now. The queue and the connection belong to
one **organisation**; another organisation sees nothing of it.

The console page and the landing footer both link to the public Vyzorix Page
(`https://www.facebook.com/1533984456463972`) with a **Follow Vyzorix on
Facebook** action. That link is public by design; it carries no credentials.

---

## Who can use it

| Role | Access |
|:--|:--|
| `super_admin` | Full access by default (`marketing.read`, `marketing.write`, `marketing.delete`). |
| `admin`, `operator`, `viewer` | **No access by default.** A super admin can issue a **time-boxed elevation** (1–1440 minutes) from Permissions. When it expires, the tab disappears again. |
| Service accounts | `marketing:reader` / `marketing:writer` fixed roles, but only a caller who already holds the actions can grant them. |

Publishing to a public Page is outward-facing, so it is deliberately not part of
any default org role.

---

## Requirements

1. A **Meta app** of type *Business* with the **“Manage everything on your Page”**
   use case.
2. A **business portfolio** that owns the Page. A Page created on a personal
   profile must be claimed into the portfolio first.
3. A **system user** in that portfolio with the Page assigned as **Manage Page**
   (full control).
4. A **system-user token** with:
   - `pages_show_list`
   - `pages_read_engagement`
   - `pages_manage_posts`
   - `pages_manage_metadata`
5. The token must be generated **after** the Page is assigned. A token generated
   before assignment has no Page in its `granular_scopes` and cannot publish.

---

## Setup, step by step

1. **Create the app** at `https://developers.facebook.com/apps` → Create app →
   Business → “Manage everything on your Page”. Copy the **App ID**.
2. **Link the portfolio**: App → Settings → Basic → business portfolio.
3. **Claim the Page**: Business Settings → Accounts → Pages → Add.
4. **Create the system user**: Business Settings → Users → System users → Add
   (`vyzorix-publisher`, role Admin).
5. **Assign the Page**: system user → Assign assets → Pages → select the Page →
   enable **Manage Page** → Save.
6. **Generate the token**: system user → Generate new token → select the app →
   tick the four scopes → copy it once.
7. **Connect in Vyzorix**: Marketing → Facebook → paste App ID, Page ID, token →
   **Connect and verify**. Press **Test** to re-check at any time.

The Page ID may be the **global** id (`61597390866583`) or the **assigned** id
(`1533984456463972`). The server resolves the id that accepts writes and stores
that one.

---

## How it works

### Data model

| Table | Purpose |
|:--|:--|
| `social_connections` | One row per `(org_id, provider)`. App id, encrypted app secret, encrypted token, Page id/name/link, status, last check. |
| `social_posts` | Draft/scheduled/posting/posted/failed/canceled posts with `scheduled_at`, `attempts`, `facebook_post_id`, `permalink_url`, `last_error`. |

### Token resolution

A system-user token is **not** a Page token. `facebook.Client.ResolvePage`:

1. tries `GET /{page}?fields=access_token`;
2. otherwise reads `GET /me/assigned_pages?fields=id,name,access_token` and matches
   by id or name;
3. caches the resolved Page id and token for the request.

Writes use the resolved Page id. The global Page id returns
`(#100) The global id … is not allowed for this call`.

### Publishing

- The `social-publisher` worker runs every **30 seconds**.
- `DuePosts` selects `scheduled`/`failed` rows whose `scheduled_at` is due and whose
  connection is `connected`, up to 20 per run.
- `ClaimPost` flips the row to `posting` with a conditional update; only one worker
  wins, so multiple instances are safe.
- Transient Graph errors retry after 1 m, 5 m, 15 m, 1 h, 6 h. After **5 attempts**
  the post is terminally `failed`.
- Permanent errors (permissions, invalid token) fail immediately.
- `Post now` claims and publishes synchronously and returns the updated post.

### Security

- The app secret and token are encrypted with AES-256-GCM (key derived from
  `SESSION_SECRET`) before they reach the database.
- The API never returns them: the connection JSON carries `has_app_secret` and
  `has_token` booleans only.
- Every query is scoped by `org_id`; another organisation cannot read a connection
  or a post, even with a valid session.
- Rotating `SESSION_SECRET` makes stored connections unreadable; reconnect.

---

## API

| Method | Path | Permission | Purpose |
|:--|:--|:--|:--|
| GET | `/v1/marketing/facebook` | `marketing.read` | Connection (no secrets) |
| PUT | `/v1/marketing/facebook` | `marketing.write` | Connect or update; verifies Graph first |
| DELETE | `/v1/marketing/facebook` | `marketing.write` | Remove credentials and unpublished posts |
| POST | `/v1/marketing/facebook/test` | `marketing.write` | Live Graph check |
| POST | `/v1/marketing/facebook/media` | `marketing.write` | Upload an image (multipart `file`, max 15 MB) |
| GET | `/v1/marketing/facebook/overview` | `marketing.read` | Followers, Page likes, post count |
| GET | `/v1/marketing/facebook/feed` | `marketing.read` | Every Page post, with engagement counts |
| PATCH | `/v1/marketing/facebook/feed/{postId}` | `marketing.write` | Edit any post (including external) |
| DELETE | `/v1/marketing/facebook/feed/{postId}` | `marketing.write` | Delete any post (including external) |
| GET | `/v1/marketing/facebook/feed/{postId}/comments` | `marketing.read` | Comments |
| POST | `/v1/marketing/facebook/feed/{postId}/comments` | `marketing.write` | Comment as the Page |
| DELETE | `/v1/marketing/facebook/comments/{commentId}` | `marketing.write` | Delete a comment |
| POST | `/v1/marketing/facebook/comments/{commentId}/like` | `marketing.write` | Like a comment |
| POST | `/v1/marketing/facebook/feed/{postId}/reactions` | `marketing.write` | Like as the Page (only LIKE is supported for Pages) |
| DELETE | `/v1/marketing/facebook/feed/{postId}/reactions` | `marketing.write` | Remove the Page's like (`?type=LIKE`) |
| POST | `/v1/marketing/facebook/feed/{postId}/share` | `marketing.write` | Share to the Page feed |
| GET | `/v1/marketing/facebook/posts` | `marketing.read` | Queue, newest first |
| POST | `/v1/marketing/facebook/posts` | `marketing.write` | Create draft or scheduled post |
| PATCH | `/v1/marketing/facebook/posts/{id}` | `marketing.write` | Edit a post; a published post accepts the message only and updates Graph |
| DELETE | `/v1/marketing/facebook/posts/{id}` | `marketing.write` | Delete a post; a published post is deleted from Facebook and marked `deleted` |
| POST | `/v1/marketing/facebook/posts/{id}/post-now` | `marketing.write` | Publish immediately |

Limits: body ≤ 5000 characters; `link_url` and `image_url` must be `https`;
`scheduled_at` is epoch milliseconds (`0`/absent = draft). `image_url` publishes
through `/{page}/photos` with the body as the caption.

Media uploads use `POST /marketing/facebook/media` with a multipart `file` field.
The server stores it as an unpublished Page photo and returns `media_id`; the post
is published with `attached_media`, so a scheduled post never depends on a file on
the API instance. Uploads are limited to 15 MB and images only.

---

## Troubleshooting

| Symptom | Cause | Fix |
|:--|:--|:--|
| `(#100) The global id … is not allowed for this call` | Token is not the Page token, or the Page is not assigned | Assign the Page to the system user, regenerate the token |
| `me/assigned_pages` is empty | No Page asset on the system user | Business Settings → system user → Assign assets → Pages |
| `this token cannot publish to the Page` | No publishable Page found for the token | Reassign, regenerate, reconnect |
| `Test` fails with an OAuth error | Token revoked, app secret rotated, or Page removed | Generate a new token |
| Scheduled post never runs | Connection status is not `connected`, or the worker is stopped | Press Test; check API logs for `social-publisher` |
| Post stays `failed` after 5 attempts | Repeated transient errors | Inspect `error`, fix the Page/token, press **Post now** |

---

## Testing

- `go test ./internal/application/social/...` — encryption, validation, scheduling,
  org isolation, publish, retry policy, published-post lock.
- `go test ./internal/infrastructure/storage/...` — schema and SQL.
- Live (opt-in):
  ```bash
  FACEBOOK_PAGE_TOKEN=… FACEBOOK_PAGE_ID=… \
    go test ./internal/infrastructure/facebook/... ./internal/application/social/... -run AgainstGraphAPI -v
  ```
  The live tests only verify and connect; they never publish.

---

## Editing and deleting published posts

- **Like / unlike** a post as the Page. Facebook's API exposes only `LIKE` for Pages;
  other reaction types need a user token and are refused with a clear error.
- **Edit** a published post: only the message changes; Vyzorix sends it to Graph and
  updates the local row. Link, image and schedule are fixed after publishing.
- **Delete** a published post: Vyzorix deletes it from Facebook first, then marks the
  row `deleted` and keeps it for the audit trail. A failed Graph delete leaves the row
  published so you can retry.

## Not included (yet)

- Editing the Page profile (about/description/website) from the console — the first
  set was applied through Graph directly.
- Instagram, Threads, or cross-posting.
