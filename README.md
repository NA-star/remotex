# RemoteX

Self-hosted, fixed-endpoint remote access platform.

- **Primary differentiator:** predictable customer-facing endpoints (fixed public IP / allowlisted domain, outbound TCP 443, WSS relay-only).
- **Target platforms:** Windows, Linux, Android, iOS.
- **Status:** Milestone 1 — Backend Foundation (auth + organizations + audit + rate limiting).

## Repository layout

    backend/           Go API service
    infrastructure/    Nginx, deployment configs
    docs/              Architecture, API, protocol specifications

## Local development (Milestone 1)

See `docs/GETTING_STARTED.md`.

## Documentation

- `docs/GETTING_STARTED.md` — local setup
- `docs/API_OPENAPI.yaml` — REST contract