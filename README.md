# Live Poll

Live Poll is a real-time polling app. A signed-in user can create a poll, share a link, and watch votes update live as people vote.

## Live links

- **Frontend (Vercel):** https://live-pollls.vercel.app

## Overview

Flow:

1. A user signs up / logs in.
2. The user creates a poll (question, 2–10 options, single/multiple choice, optional expiry).
3. The app generates a shareable poll link (`/poll/:id`).
4. Anyone with the link can vote (login not required).
5. Results update in real time over WebSocket (no page refresh).

## Stack

| Layer | Tech | Role |
|---|---|---|
| Frontend | React + Vite + Tailwind | UI, auth state, poll forms, voting/results pages |
| Backend | Go + Gin | REST API, validation, auth, vote handling, WebSocket endpoint |
| Database | MongoDB | Durable storage for users, polls, and vote records |
| Realtime/cache | Redis | Live counts, duplicate-vote dedupe, rate limiting, pub/sub fan-out |

## Architecture

```mermaid
flowchart LR
    U[Browser / Voter] -->|HTTP| FE[React + Vite frontend]
    FE -->|REST /api/*| API[Gin API]
    FE -->|WS /ws/polls/:id| WS[WebSocket hub]

    API -->|users, polls, votes| MDB[(MongoDB)]
    API -->|HINCRBY counts / SADD voters / rate limit| R[(Redis)]
    API -->|PUBLISH poll:{id}| R

    WS -->|SUBSCRIBE poll:{id}| R
    WS -->|counts/viewers messages| FE
    R -->|pub/sub message| WS
```

### Role of each part

- **React (frontend)**
  - Renders auth, dashboard, create-poll, and public poll pages.
  - Calls the API through `frontend/src/api/client.js` (`VITE_API_URL`).
  - Opens a live WebSocket via `frontend/src/hooks/useLivePoll.js` (`VITE_WS_URL`) and updates results/counts/watchers in real time.

- **Gin (backend)**
  - Exposes REST endpoints (`/api/auth/*`, `/api/polls/*`) and WebSocket endpoint (`/ws/polls/:id`).
  - Validates input at the boundary (request body, IDs, option rules, auth/ownership checks).
  - Handles voting flow in `backend/internal/services/votes.go`.

- **MongoDB (durable data)**
  - Stores users (`backend/internal/db/users.go`).
  - Stores polls (`backend/internal/db/polls.go`).
  - Stores vote records (`backend/internal/db/votes.go`) with a unique index on `(poll_id, voter_key)` as a safety net.

- **Redis (fast live state + realtime)**
  - **Counts via `HINCRBY`:** poll option counts are stored in `poll:{id}:counts` (`backend/internal/db/poll_counts.go`). Votes increment counts atomically and totals are read from Redis.
  - **Dedupe via sets:** `SADD poll:{id}:voters` claims a voter key atomically; duplicate votes are rejected.
  - **Pub/Sub for realtime:** after a successful vote, backend publishes a JSON update to channel `poll:{id}`. The realtime hub (`backend/internal/realtime/hub.go`) subscribes once per poll and broadcasts to all connected WebSocket clients.
  - **Viewer count:** `poll:{id}:viewers` tracks active watchers.
  - **Rate limiting:** fixed-window Redis counter limits vote attempts per IP.

## Repository layout

```text
live-poll/
├── frontend/                 # React + Vite app
│   ├── src/api/              # Axios API client
│   ├── src/context/          # Auth context
│   ├── src/hooks/            # useLivePoll WebSocket hook
│   ├── src/pages/            # Login/Signup/Dashboard/Create/Poll
│   └── vercel.json           # SPA rewrite for React Router
├── backend/                  # Go + Gin API
│   ├── cmd/server/main.go    # Composition root / routes
│   ├── internal/config/      # Env config
│   ├── internal/db/          # MongoDB + Redis stores
│   ├── internal/handlers/    # HTTP/WS handlers
│   ├── internal/middleware/  # Auth/CORS/recovery
│   ├── internal/models/      # Domain models
│   ├── internal/realtime/    # WebSocket hub + Redis pub/sub
│   ├── internal/services/    # Business logic
│   ├── Dockerfile
│   └── .env.example
└── README.md
```

## Environment variables

### Backend (`backend/.env`)

| Variable | Required | Description |
|---|---|---|
| `PORT` | No | API port (default `8080`) |
| `MONGO_URI` | Yes | MongoDB connection string |
| `MONGO_DB` | Yes | MongoDB database name |
| `REDIS_URL` | Yes | Redis URL (`rediss://` for TLS) |
| `JWT_SECRET` | Yes | Secret used to sign JWTs |
| `CORS_ORIGIN` | Yes | Allowed frontend origin(s), comma-separated |

Example: see `backend/.env.example`.

### Frontend (`frontend/.env`)

| Variable | Required | Description |
|---|---|---|
| `VITE_API_URL` | Yes | Backend base URL (e.g. `https://your-api.onrender.com`) |
| `VITE_WS_URL` | Yes | Backend WS base URL (e.g. `wss://your-api.onrender.com`) |

Example: see `frontend/.env.example`.

## Run locally

### Prerequisites

- Go (matching `backend/go.mod`)
- Node.js + npm
- MongoDB
- Redis

### 1) Backend

```bash
cd backend
cp .env.example .env
# edit .env with real local values
go mod download
go run ./cmd/server
```

Backend runs on `http://localhost:8080`.

### 2) Frontend

```bash
cd frontend
cp .env.example .env
# set VITE_API_URL=http://localhost:8080
# set VITE_WS_URL=ws://localhost:8080
npm install
npm run dev
```

Frontend runs on `http://localhost:5173`.

## API endpoints

### Auth

| Method | Path | Auth | Description |
|---|---|---|---|
| `POST` | `/api/auth/signup` | No | Create account, returns JWT + user |
| `POST` | `/api/auth/login` | No | Login, returns JWT + user |
| `GET` | `/api/auth/me` | Bearer | Current authenticated user |

### Polls

| Method | Path | Auth | Description |
|---|---|---|---|
| `POST` | `/api/polls` | Bearer | Create poll |
| `GET` | `/api/polls/mine` | Bearer | List my polls with total votes |
| `GET` | `/api/polls/:id` | No | Get poll + current counts |
| `POST` | `/api/polls/:id/vote` | Optional | Vote (logged-in or anonymous) |
| `PATCH` | `/api/polls/:id/close` | Bearer | Close poll (owner only) |
| `DELETE` | `/api/polls/:id` | Bearer | Delete poll (owner only) |

### Realtime / health

| Method | Path | Description |
|---|---|---|
| `GET` | `/ws/polls/:id` | WebSocket live updates (counts + viewers) |
| `GET` | `/health` | MongoDB/Redis health check |

### Request/response notes

- Create poll body: `{ "question": "...", "options": ["A","B"], "allowMultiple": false, "expiresAt": "..." }`
- Vote body: `{ "optionIds": ["<option-id>"] }`
- Vote success returns updated `counts` and `totalVotes`.
- Errors use a consistent JSON envelope: `{ "error": { "code": "...", "message": "...", "fields": { ... } } }`.

## Security decisions

- **Password hashing:** passwords are hashed with bcrypt (`backend/internal/services/auth.go`); plain passwords are never stored.
- **JWT auth:** login/signup returns a signed JWT (24h). Protected routes require `Authorization: Bearer <token>`.
- **Server-side validation:** backend validates all input (auth fields, poll question/options, ObjectIDs, vote option IDs, closed/expired state, ownership).
- **Duplicate-vote protection:** authenticated voters keyed by user ID; anonymous voters keyed by hashed IP + voter ID. Redis `SADD` provides atomic dedupe; Mongo unique `(poll_id, voter_key)` is a safety net.
- **Rate limiting:** vote endpoint is limited to 20 requests/min per IP (Redis fixed-window limiter).
- **CORS/origin checks:** API CORS is restricted by `CORS_ORIGIN`; WebSocket upgrade also checks origin.
- **No secrets in source:** `.env` files are ignored; `.env.example` documents required vars.

## Trade-offs / what I’d improve

- **Trade-off: Redis for fast counters, Mongo for durability.** This makes live reads/updates fast, but adds consistency/rollback complexity (handled in vote service).
- **Trade-off: anonymous dedupe is practical, not perfect.** IP+cookie/header reduces repeat votes but cannot fully prevent determined abuse.
- **Improve:** add end-to-end tests (API + browser WS flow) and CI.
- **Improve:** add poll editing, richer analytics, and admin/moderation controls.
- **Improve:** better observability (structured logs/metrics) and production hardening (timeouts/config tuning, deployment runbooks).

## Development checks

```bash
# Backend
cd backend
go vet ./...
go test -count=1 ./...

# Frontend
cd frontend
npm run lint
npm run build
```
