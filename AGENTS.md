# Engineering Guidelines

## Stack

- **Frontend:** React (Vite)
- **Backend:** Go with Gin
- **Database:** MongoDB
- **Cache / pub-sub:** Redis

## Repository layout

Keep the frontend and backend fully separate. Each is an independent project
with its own dependencies, tooling, and build. Do not import code across the
`frontend/` and `backend/` boundary.

The backend uses a layered structure:

```text
backend/
├── cmd/server/main.go       # Composition root: wire dependencies, start the server
└── internal/
    ├── config/              # Environment configuration
    ├── db/                  # MongoDB and Redis clients
    ├── models/              # Domain types
    ├── handlers/            # HTTP request/response handling
    ├── httpx/               # Shared HTTP response helpers
    ├── middleware/          # Cross-cutting Gin middleware
    ├── services/            # Business logic
    └── realtime/            # Live updates (WebSockets, Redis pub/sub)
```

Keep handlers thin. Put business logic in `services`, persistence in `db`, and
HTTP-only concerns in `handlers` and `middleware`. `cmd/server/main.go` should
only compose these layers and start the application.

## Rules

- **Always validate input server-side.** Never rely on frontend validation or
  trust client-supplied data. Validate request bodies, query parameters, route
  parameters, and headers at the backend boundary before using them.
- **Never commit secrets.** No credentials, API keys, connection strings, or
  tokens in source control.
- **Use environment variables with a `.env.example`.** Keep `.env` files out of
  git, and document every required variable with safe placeholder values in
  `.env.example`.
- **Keep frontend and backend fully separate.** No shared source tree, no
  cross-project imports, and no coupling through internal file paths.
- **Write clean, commented, idiomatic code.** Follow the conventions of the
  language and framework in use. Comment intent and non-obvious decisions, not
  self-evident code. Keep functions focused and names descriptive.

## Frontend conventions

- Use function components and React hooks.
- Keep API access in a dedicated module rather than scattering `fetch` calls
  through components.
- Use the Vite dev server for local development and keep configuration in
  `vite.config.js`.
- Configure the API base URL through Vite environment variables prefixed with
  `VITE_`; never hard-code secrets in the frontend.

## Backend conventions

- Format Go code with `gofmt` and keep it passing `go vet`.
- Return consistent JSON errors from handlers and never leak internal errors or
  stack traces to clients.
- Read configuration through `internal/config`; do not call `os.Getenv`
  throughout the codebase.
- Add tests alongside the package they cover.
- Use MongoDB for durable data and Redis for ephemeral state and pub/sub.

## Commands

```bash
# Backend
cd backend
go run ./cmd/server
go test ./...
go vet ./...

# Frontend
cd frontend
npm install
npm run dev
npm run build
npm run lint
```
