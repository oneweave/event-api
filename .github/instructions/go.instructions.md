---
applyTo: "**/*.go"
---

# Go Instructions

This file contains always-on Go guidance. For repository conventions, schema alignment, and architecture rules, see `AGENTS.md`.

# Always-On Rules

- Handle all returned errors explicitly.
- Wrap propagated errors with `fmt.Errorf` and `%w`.
- Use the request parent context for production paths; only use `context.Background()` in exceptional cases or tests.
- Keep code idiomatic and readable (explicit over clever).

# Notes

- Keep this file short and stable.
- Put detailed repository conventions and schema-alignment guidance in `AGENTS.md`, not here.
