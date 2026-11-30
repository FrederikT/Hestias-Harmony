# ADR 0003: Single-Household Authentication, Kiosk Tokens & Collector Security

- **Status:** Accepted
- **Date:** 2026-11-30

## Context

Hestia's Harmony must be safely reachable from outside the home network (NFR-006, NFR-011) without exposing the internal Zigbee network, without requiring an external identity provider, and while supporting dedicated wall-mounted kiosk displays (FR-013, FR-015).

## Decision

1. **Single-Household Authentication:**
   - Local accounts with `admin` and `user` roles.
   - Passwords hashed with Argon2id (OWASP recommended parameters).
   - Opaque, cryptographically random session tokens stored as SHA-256 hashes in PostgreSQL and delivered via `HttpOnly`, `SameSite=Lax` (and `Secure` when TLS is enabled) cookies.
   - Architecture keeps an auth-provider boundary so optional OIDC support can be added later without changing domain logic.
2. **Read-Only Kiosk Display Tokens:**
   - Admins can issue device-scoped, individually revocable read-only tokens bound to a specific default dashboard.
   - Kiosk tokens grant strictly read-only access to dashboard/live endpoints—never configuration, user management, or ingestion.
3. **Collector Credentials:**
   - Ingestion (`POST /api/v1/ingest/batch`) is authenticated by default via individually revocable collector Bearer tokens (stored hashed in PostgreSQL).
   - Collectors initiate outbound HTTPS connections to Hestia Core; no inbound port forwarding into the home Zigbee network is required.
4. **Network & SSRF Safeguards:**
   - Compatible with TLS-terminating reverse proxies (Caddy/Traefik/Nginx) and optional private overlay networks such as Tailscale (no product dependency).
   - Configurable outbound URLs (weather providers, future adapters) enforce HTTPS, timeouts, and DNS-resolved IP filtering against SSRF.

## Consequences

- **Positive:** Zero mandatory third-party identity dependencies; strong least-privilege isolation between users, wall displays, and edge collectors.
- **Negative:** Local session/token management must be maintained and covered by dedicated security tests.
