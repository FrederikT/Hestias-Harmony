# Security Policy

## Reporting a Vulnerability

Please **do not** report security vulnerabilities through public GitHub issues.

Instead, report vulnerabilities privately via **GitHub Security Advisories** ("Report a vulnerability" under the repository's **Security** tab). Include:

- A clear description of the issue and affected component (`hestia-core`, `hestia-collector`, `web/`, or `deploy/`).
- Steps to reproduce or a minimal proof of concept.
- Potential impact and any suggested remediation.

## Security Design Expectations

- Hestia's Harmony is designed for self-hosted deployments behind a TLS-terminating reverse proxy (e.g., Caddy, Traefik, Nginx) or private overlay network (e.g., Tailscale) with `HESTIA_COOKIE_SECURE=true`.
- Keep collector tokens (`hct_...`), kiosk tokens (`htk_...`), database passwords, VAPID private keys, and optional Sentinel API keys strictly in environment configuration—never in version control.
- Demo mode (`HESTIA_SYNTHETIC_DEMO=true` with `HESTIA_COOKIE_SECURE=false`) is strictly for local evaluation and must not be exposed to untrusted networks.
