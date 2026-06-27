# chatapp — Group Chat Backend (Go)

A REST + WebSocket group-chat backend in Go (Gin), backed by PostgreSQL, with
image uploads to Google Cloud Storage, JWT authentication, and a Redis Pub/Sub
backplane so it can run as multiple horizontally-scaled instances.

## Features

1. Create a group — `POST /groups`
2. Add members to a group — `POST /groups/:id/members`
3. Chat (text or image) once a group has **≥2 members**, visible to all members,
   delivered live over WebSocket — `POST /groups/:id/messages`, `GET /ws`
4. Freeze a group so no one can post — `POST /groups/:id/freeze` / `unfreeze`
5. Database recommendation — see [Why PostgreSQL](#why-postgresql-feature-5)
6. List a user's groups, each with its last message — `GET /groups`

## Architecture

```
cmd/server            entrypoint: config, db, gcs, hub, router
internal/config       env-based configuration
internal/db           pgx pool + embedded SQL migrations
internal/models       domain structs
internal/repository   SQL data access (users, groups, members, messages)
internal/auth         bcrypt, JWT, gin auth middleware
internal/storage      Google Cloud Storage image uploader
internal/ws           WebSocket hub, client pumps, and Redis Pub/Sub backplane
internal/handlers     HTTP/WebSocket handlers + router
```

Message flow: a `POST /groups/:id/messages` validates membership, the ≥2-member
rule and freeze state, persists the message **and** updates the group's
denormalized `last_message_*` columns in one transaction, then **publishes** the
saved message to the Redis backplane. Every instance is subscribed; each
delivers the message to its own locally-connected members of that group.

## Running multiple instances (horizontal scaling)

The WebSocket hub is per-process, so a naive multi-container deployment would
only deliver a message to clients connected to the *same* container that
received the `POST`. Redis Pub/Sub fixes this:

```
   Bob ──ws──► Instance A          Alice ──POST──► Instance B
                                       │ persist to Postgres (shared)
                                       │ PUBLISH {group, msg} ──► Redis
                                       ▼
          Redis "chat:broadcast" ──► every instance's subscriber
                                       │
   Instance A subscriber ─────────────┘ → local hub → Bob's socket ✅
```

- Publishing and local delivery are decoupled: `POST` publishes to Redis; a
  per-instance subscriber goroutine (`Backplane.Run`) calls the **local**
  `Hub.Broadcast`. The publishing instance delivers via the same path, so there
  is one uniform code path.
- All instances share one `chat:broadcast` channel and filter by their own local
  subscriptions (`Hub.Broadcast` is a no-op for groups it has no clients in).
  For very high throughput this can be sharded into per-group channels.
- No sticky sessions are needed: a WebSocket is a single long-lived TCP
  connection that naturally stays on one instance. The load balancer only needs
  to support WS upgrades.
- Redis Pub/Sub is at-most-once. That's acceptable because Postgres is the source
  of truth — on reconnect a client refetches history via `GET /groups/:id/messages`.

Run two instances locally against shared Postgres + Redis:

```bash
docker compose up -d postgres redis
PORT=8080 go run ./cmd/server &
PORT=8081 go run ./cmd/server &
# a client on :8080 receives messages posted to :8081, and vice versa
```

## Why PostgreSQL (feature #5)

For this scope, **a single PostgreSQL database** is the right choice:

- Users, groups, membership and messages all need transactional consistency
  (e.g. adding a member must atomically bump `member_count`).
- Messages are append-only and time-ordered. The index
  `messages(group_id, created_at DESC)` makes history reads and "latest message"
  lookups fast.
- **Images are never stored in the DB** — only the GCS object URL is. This keeps
  rows small and the database fast.
- The "last message per group" query (feature #6) is O(1) per group because we
  denormalize `last_message_at` / `last_message_preview` onto `groups` in the
  same transaction as each insert (instead of a `DISTINCT ON` subquery).

**When to outgrow Postgres:** if message volume becomes very large (millions/day,
heavy fan-out), move *only the messages table* to a wide-column store such as
**Cassandra/ScyllaDB**, partitioned by `group_id` and clustered by `created_at`.
That's a future optimization — Postgres comfortably handles small-to-mid scale.

## Running locally

1. Start Postgres and Redis (and optionally the GCS emulator):

   ```bash
   docker compose up -d postgres redis
   # optional, for local image uploads:
   docker compose up -d fake-gcs
   ```

2. Configure env (copy and edit):

   ```bash
   cp .env.example .env
   set -a && source .env && set +a
   ```

   For real GCS, set `GCS_BUCKET` and either `GCS_CREDENTIALS_FILE` or use
   `gcloud auth application-default login`. For the emulator, set
   `STORAGE_EMULATOR_HOST=http://localhost:4443` and create the bucket once:

   ```bash
   curl -X POST 'http://localhost:4443/storage/v1/b?project=dev' \
     -H 'Content-Type: application/json' -d '{"name":"chatapp-images"}'
   ```

3. Run the server (migrations run automatically on startup):

   ```bash
   go run ./cmd/server
   ```

## API quick reference

All routes except `/auth/*` and `/health` require `Authorization: Bearer <jwt>`.
The WebSocket route also accepts `?token=<jwt>` for clients that can't set headers.

| Method | Path | Purpose |
|---|---|---|
| POST | `/auth/register` | Create account → `{user, token}` |
| POST | `/auth/login` | Login → `{user, token}` |
| POST | `/groups` | Create group (feature #1) |
| GET | `/groups` | List my groups + last message (feature #6) |
| POST | `/groups/:id/members` | Add member by `user_id` or `email` (feature #2) |
| GET | `/groups/:id/members` | List members |
| POST | `/groups/:id/freeze` | Freeze (owner only, feature #4) |
| POST | `/groups/:id/unfreeze` | Unfreeze (owner only) |
| POST | `/uploads` | Multipart image upload → `{image_url}` |
| POST | `/groups/:id/messages` | Post `{type:"text"\|"image", content?, image_url?}` (feature #3) |
| GET | `/groups/:id/messages` | History (`?limit=&before=`) |
| GET | `/ws` | WebSocket: live messages for all my groups (feature #3) |

## End-to-end walkthrough (curl)

```bash
BASE=http://localhost:8080

# 1. Register two users
ALICE=$(curl -s -X POST $BASE/auth/register -H 'Content-Type: application/json' \
  -d '{"email":"alice@example.com","username":"alice","password":"secret1"}' | jq -r .token)
BOB_JSON=$(curl -s -X POST $BASE/auth/register -H 'Content-Type: application/json' \
  -d '{"email":"bob@example.com","username":"bob","password":"secret1"}')
BOB=$(echo "$BOB_JSON" | jq -r .token)
BOB_ID=$(echo "$BOB_JSON" | jq -r .user.id)

# 2. Alice creates a group
GID=$(curl -s -X POST $BASE/groups -H "Authorization: Bearer $ALICE" \
  -H 'Content-Type: application/json' -d '{"name":"Weekend Trip"}' | jq -r .id)

# 3. Posting now fails (only 1 member) -> 409
curl -s -o /dev/null -w "%{http_code}\n" -X POST $BASE/groups/$GID/messages \
  -H "Authorization: Bearer $ALICE" -H 'Content-Type: application/json' \
  -d '{"type":"text","content":"hi"}'   # 409

# 4. Add Bob
curl -s -X POST $BASE/groups/$GID/members -H "Authorization: Bearer $ALICE" \
  -H 'Content-Type: application/json' -d "{\"user_id\":\"$BOB_ID\"}"

# 5. (Optional) open a live socket as Bob in another terminal:
#    websocat "ws://localhost:8080/ws?token=$BOB"

# 6. Alice posts a text message -> Bob's socket receives it
curl -s -X POST $BASE/groups/$GID/messages -H "Authorization: Bearer $ALICE" \
  -H 'Content-Type: application/json' -d '{"type":"text","content":"hello team"}'

# 7. Image: upload then post
URL=$(curl -s -X POST $BASE/uploads -H "Authorization: Bearer $ALICE" \
  -F "file=@/path/to/pic.png" | jq -r .image_url)
curl -s -X POST $BASE/groups/$GID/messages -H "Authorization: Bearer $ALICE" \
  -H 'Content-Type: application/json' -d "{\"type\":\"image\",\"image_url\":\"$URL\"}"

# 8. Freeze -> Bob can't post (403); unfreeze restores it
curl -s -X POST $BASE/groups/$GID/freeze -H "Authorization: Bearer $ALICE"
curl -s -o /dev/null -w "%{http_code}\n" -X POST $BASE/groups/$GID/messages \
  -H "Authorization: Bearer $BOB" -H 'Content-Type: application/json' \
  -d '{"type":"text","content":"blocked?"}'   # 403
curl -s -X POST $BASE/groups/$GID/unfreeze -H "Authorization: Bearer $ALICE"

# 9. Bob lists his groups with the last message
curl -s $BASE/groups -H "Authorization: Bearer $BOB" | jq
```

## Notes

- Migrations live in `internal/db/migrations` and run automatically at startup
  (tracked in a `schema_migrations` table).
- If GCS is not configured the server still runs; `/uploads` returns `503`.
