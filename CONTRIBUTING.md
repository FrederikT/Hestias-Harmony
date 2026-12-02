# Contributing to Hestia's Harmony

Thank you for your interest in contributing to **Hestia's Harmony**!

## Architectural Guardrails

All contributions must respect the project's non-negotiable boundaries:

1. **Advisory only:** Never add physical actuator control (valves, fans, windows, HVAC).
2. **No runtime generative AI:** All comfort rules, ventilation recommendations, anomaly detection, and forecasts must remain deterministic, classical, and explainable.
3. **Temperature-only baseline:** Every feature, API response, and UI component must degrade cleanly when humidity, CO₂, air quality, or weather data are absent.
4. **Epistemic honesty:** Always distinguish `measured`, `derived`, `estimated`, and `forecast` data.
5. **Zone integrity:** Outdoor and sheltered-outdoor sensors must never leak into indoor averages or indoor ventilation rules.
6. **English technical artifacts:** All code, comments, documentation, ADRs, OpenAPI specs, and Conventional Commits must be written in English (UI copy supports `DE` and `EN` via `web/src/i18n/`).
7. **Privacy hygiene:** Never commit real addresses, coordinates, private hostnames/IPs, secrets, or real sensor dumps.

## Local Verification Before Opening a PR

```bash
go vet ./...
go test -race ./...
cd web && npm run typecheck && npm test -- --run && npm run build
```

Use [Conventional Commits](https://www.conventionalcommits.org/) (`feat:`, `fix:`, `docs:`, `test:`, `refactor:`, `chore:`, `ci:`).
