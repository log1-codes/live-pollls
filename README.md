# Live Poll

A monorepo for a real-time live polling application. Polls will be created by
presenters, answered by audiences, and updated live via WebSockets.

> **Status:** authentication, poll management, voting, and Redis live updates
> are implemented. WebSocket fan-out is next.

## Stack

| Layer     | Technology                        |
| --------- | --------------------------------- |
| Frontend  | React + Vite                      |
| Backend   | Go + Gin                          |
| Database  | MongoDB                           |
| Realtime  | Redis (pub/sub) + WebSockets      |

## Repository layout

```text
live-poll/
├── frontend/              # React + Vite single-page app
│   ├── src/
│   └── package.json
├── backend/               # Go + Gin API
│   ├── cmd/server/        # Application entrypoint
│   ├── internal/
│   │   ├── config/        # Environment-based configuration
│   │   ├── db/            # MongoDB and Redis clients
│   │   ├── models/        # Domain types
│   │   ├── handlers/      # HTTP handlers
│   │   ├── middleware/    # Gin middleware
│   │   ├── services/      # Business logic
│   │   └── realtime/      # Live update transport
│   ├── .env.example
│   └── go.mod
├── AGENTS.md              # Engineering guidelines for contributors
└── .gitignore
```

Frontend and backend are independent projects. Each has its own dependencies
and tooling, and neither imports code from the other.

## Prerequisites

- Go 1.27 or newer
- Node.js 22 or newer and npm
- MongoDB
- Redis

## Backend

```bash
cd backend
cp .env.example .env     # local values only; never commit .env
go mod download
go run ./cmd/server
```

The API listens on `http://localhost:8080` by default. It reads a `.env` file
when present, without overriding variables already set in the environment.

### Configuration

| Variable      | Required | Description                                      |
| ------------- | -------- | ------------------------------------------------ |
| `PORT`        | No       | HTTP port, defaults to `8080`                    |
| `MONGO_URI`   | Yes      | MongoDB connection string                        |
| `MONGO_DB`    | Yes      | MongoDB database name                            |
| `REDIS_URL`   | Yes      | Redis URL; `rediss://` enables TLS               |
| `JWT_SECRET`  | Yes      | Secret used to sign JWTs                         |
| `CORS_ORIGIN` | Yes      | Allowed origin(s), comma-separated; `*` allows all |

See `backend/.env.example` for example values. Generate a real JWT secret with
`openssl rand -hex 32`.

### Authentication

| Method | Path              | Auth   | Description                          |
| ------ | ----------------- | ------ | ------------------------------------ |
| `POST` | `/api/auth/signup`| No     | Create an account and receive a token |
| `POST` | `/api/auth/login` | No     | Log in and receive a token           |
| `GET`  | `/api/auth/me`    | Bearer | Return the authenticated user        |

Signup and login accept:

```json
{
  "name": "Alice",
  "email": "alice@example.com",
  "password": "password123"
}
```

`name` must be 2–50 characters, `email` must be valid, and `password` must be at
least 8 characters. Signup returns `201`; login returns `200`. Both return the
public user and a JWT valid for 24 hours:

```json
{
  "token": "<jwt>",
  "user": {
    "id": "<mongo-object-id>",
    "name": "Alice",
    "email": "alice@example.com",
    "createdAt": "2026-01-01T00:00:00Z"
  }
}
```

Send the token to protected routes as `Authorization: Bearer <jwt>`. Emails are
normalized to lowercase and enforced unique with a MongoDB index.

Errors use a consistent envelope:

```json
{
  "error": {
    "code": "validation_error",
    "message": "invalid input",
    "fields": {
      "password": "password must be at least 8 characters"
    }
  }
}
```

### Polls

| Method   | Path                       | Auth   | Description                        |
| -------- | -------------------------- | ------ | ---------------------------------- |
| `POST`   | `/api/polls`               | Bearer | Create a poll                      |
| `GET`    | `/api/polls/mine`          | Bearer | List your polls with total votes   |
| `GET`    | `/api/polls/:id`           | No     | Get a poll and its current counts  |
| `POST`   | `/api/polls/:id/vote`      | Optional | Cast a vote                      |
| `PATCH`  | `/api/polls/:id/close`     | Bearer | Close your poll                    |
| `DELETE` | `/api/polls/:id`           | Bearer | Delete your poll and Redis counts  |

Create a poll with a question and 2–10 option strings:

```json
{
  "question": "Best language?",
  "options": ["Go", "Rust", "TypeScript"],
  "allowMultiple": false,
  "expiresAt": "2026-06-01T12:00:00Z"
}
```

Questions must be 3–200 characters, options 1–100 characters, and options
must be unique after trimming. `expiresAt` is optional. Creating a poll
initializes the Redis hash `poll:{id}:counts` with `0` for every option.

Public poll responses include the poll, a map of option ID to count, and the
total votes:

```json
{
  "poll": { "id": "...", "question": "...", "options": [], "isClosed": false },
  "counts": { "<option-id>": 0 },
  "totalVotes": 0
}
```

`GET /api/polls/mine` returns `{ "polls": [...] }`, with each poll including
`totalVotes`. Closing and deleting require ownership; other users receive
`403 forbidden`. Malformed poll IDs return `400 invalid_poll_id`.

### Voting

`POST /api/polls/:id/vote` is public. A valid Bearer token is optional and, when
present, attributes the vote to that user. The body selects one option, or
several when the poll allows multiple choices:

```json
{
  "optionIds": ["<option-id>"]
}
```

The server rejects votes when the poll is closed or past `expiresAt`, when an
option does not belong to the poll, when options are duplicated, or when more
than one option is sent to a single-choice poll. Successful votes return the
updated counts:

```json
{
  "pollId": "<poll-id>",
  "counts": { "<option-id>": 1 },
  "totalVotes": 1
}
```

**Duplicate-vote prevention.** Authenticated voters are keyed by user ID.
Anonymous voters send a stable ID in the `X-Voter-ID` header or the `voterId`
cookie (the server mints an HttpOnly cookie when neither is present). The
voter key is a SHA-256 hash of the client IP plus that ID, so raw addresses are
never stored. Votes are claimed with `SADD poll:{id}:voters`, counted with
`HINCRBY poll:{id}:counts`, and persisted to the MongoDB `votes` collection
with a unique `(poll_id, voter_key)` index. If persistence fails, the Redis
claim and counts are rolled back.

Vote requests are limited to 20 per minute per client IP. Excess requests
return `429 rate_limited` with `Retry-After: 60`.

After a successful vote the full update is published to the Redis channel
`poll:{id}`:

```json
{
  "type": "counts",
  "pollId": "<poll-id>",
  "counts": { "<option-id>": 1 },
  "totalVotes": 1,
  "viewers": 2
}
```

Vote errors use `400 invalid_poll_id`, `400 invalid_voter_id`,
`404 poll_not_found`, `409 poll_closed`, `409 poll_expired`,
`409 already_voted`, and `429 rate_limited`.

### Realtime

`GET /ws/polls/:id` upgrades to a WebSocket. The origin is checked against
`CORS_ORIGIN`. On connect the server sends the current counts immediately:

```json
{"type":"counts","pollId":"...","counts":{"<option-id>":0},"totalVotes":0,"viewers":1}
```

The server also broadcasts:

- `{"type":"counts",...}` when a vote is recorded (published via Redis Pub/Sub on `poll:{id}`).
- `{"type":"viewers","pollId":"...","viewers":N}` when watchers join/leave.

The hub keeps one Redis subscription per poll, shared by all local clients, and
closes it when the last client disconnects. Viewer counts are tracked in Redis
(`poll:{id}:viewers`) so counts are shared across instances. The server sends
WebSocket ping frames and closes idle/dead connections (pong timeout).

### Health check

`GET /health` pings MongoDB and Redis and returns `200` when both are reachable:

```json
{
  "status": "ok",
  "checks": {
    "mongodb": "ok",
    "redis": "ok"
  }
}
```

If either service is unavailable, the status is `degraded` and the endpoint
returns `503`. The server shuts down gracefully on `SIGINT` or `SIGTERM`.

## Frontend

```bash
cd frontend
npm install
npm run dev
```

The Vite dev server runs at `http://localhost:5173`.

Other commands:

```bash
npm run build    # production build
npm run lint     # lint with oxlint
npm run preview  # preview the production build
```

## Development guidelines

See [AGENTS.md](AGENTS.md) for the engineering conventions that apply to this
repository, including layered backend structure, server-side validation, and
secret handling.
