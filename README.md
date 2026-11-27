# Snip URL shortener

A React + Vite frontend and Go + Echo API backed by PostgreSQL.

## Project structure

```text
client/                       React + TypeScript + Vite
  src/                        Landing page, auth dialog, and link dashboard
  Dockerfile                  Vite build served by Nginx
  nginx.conf                  Frontend and API reverse proxy
server/
  cmd/api/                    HTTP server entry point
  internal/auth/              Email auth, sessions, and SMTP
  internal/shortener/         Link storage, redirects, and starring
  Dockerfile                  Go API image
docker-compose.yml            Postgres, API, and frontend services
```

## Run with Docker Compose

Copy [server/.env.example](./server/.env.example) to `server/.env` and configure
SMTP plus `ADMIN_EMAILS` (a comma-separated list of admin sign-in emails). The
server environment file is git-ignored; never commit `.env`.

Build and start PostgreSQL, the API, and frontend:

```powershell
docker compose -f docker-compose.yml up --build
```

Open `http://localhost:3000`. PostgreSQL is available on host port `5433` by
default; the API uses the internal Compose network. Change `POSTGRES_PORT` or
`FRONTEND_PORT` in the root `.env` if those host ports are occupied. For deployment, set
`SHORT_BASE_URL` in `server/.env` to the public frontend origin (the example is
`https://snip.irfans.dev`), use strong database credentials,
and set `COOKIE_SECURE=true` behind HTTPS.

Stop the services with `docker compose -f docker-compose.yml down`. The named
`postgres_data` volume keeps accounts and links across restarts. Use
`docker compose -f docker-compose.yml down -v` only to delete the database data.

## Local development

Start the database from the repository root:

```powershell
docker compose -f docker-compose.yml up -d db
```

Run the API from `server` with `DATABASE_URL` set to
`postgres://shortener:shortener@localhost:5433/shortener?sslmode=disable`.
Export the SMTP variables from the root `.env` into the shell running the API.
The API creates and updates its tables automatically at startup.

In another terminal, run the frontend:

```powershell
cd client
npm install
npm run dev
```

Vite proxies `/api/` and `/s/` to `http://localhost:8080`. Set `GO_API_PROXY`
when the API runs on a different address.

## Account and link features

- Register with an email address and password; no social login providers.
- Sign in with a password or a six-digit email code.
- Rename your profile, change your password, or reset a forgotten password by email.
- Authenticated users see only their own links and can star links for quick access.
- Passwords and email codes are bcrypt-hashed. Codes expire after 10 minutes,
  allow up to five attempts, and can be requested once per minute.
- Sessions use HTTP-only, SameSite cookies; set `COOKIE_SECURE=true` for HTTPS.
- Contact-form messages are sent to `CONTACT_TO` (defaults to the configured
  contact inbox) through the configured SMTP server.

## API v1

Public:

- `GET /api/v1/health` — health check
- `POST /api/v1/auth/register/code` and `POST /api/v1/auth/register/code/verify` — request and verify the registration email code
- `POST /api/v1/auth/register` — create an account after email verification
- `POST /api/v1/auth/login/password` — sign in with a password
- `POST /api/v1/auth/login/code` and `POST /api/v1/auth/login/code/verify` — email-code login
- `POST /api/v1/auth/password/forgot` and `POST /api/v1/auth/password/reset` — reset a forgotten password
- `POST /api/v1/contact` — send a contact-form message
- `GET /api/v1/admin/dashboard` — admin overview and link traffic (admin allowlist only)
- `GET /s/:code` — increment clicks and redirect

Session required:

- `GET /api/v1/auth/me`, `PATCH /api/v1/auth/profile`
- `POST /api/v1/auth/password/change`, `POST /api/v1/auth/logout`
- `GET /api/v1/urls`, `POST /api/v1/urls` (optional `custom_code`)
- `PUT /api/v1/urls/:code` — edit a link's short name and redirect destination
- `PUT /api/v1/urls/:code/star` — set `{"starred":true|false}`

Configure SMTP with `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASSWORD`, and
`SMTP_FROM`. The contact recipient is controlled by `CONTACT_TO`.
