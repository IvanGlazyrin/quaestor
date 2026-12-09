---
description: The Rust adapter for Quaestor - crate layout and current status.
---

# Rust adapter

`adapters/laravel-rust` - crate `quaestor-laravel-rust`, intended to be a thin
adapter over the same contract, embedding the UI with `rust-embed`.

## What exists

- `Cargo.toml` with `serde`, `serde_json`, `serde_yaml`, `rust-embed`, `regex`.
- `src/lib.rs` with the schema model (`Resource`, `Permissions`, `Navigation`,
  list and form schemas) mirroring `adapters/laravel-go` structurally.

## Status

Skeleton. The schema types exist, but there is no HTTP controller, no SQL
layer, no relation manager and no Builder yet. It is also not compiled in this
environment (no cargo toolchain installed).

The Go adapter remains the reference implementation.
