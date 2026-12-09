---
title: Rust adapter
keywords: Rust admin panel adapter, rust-embed
description: The Rust adapter for Quaestor - crate layout and current status.
---


# Rust adapter

`adapters/laravel-rust` - crate `quaestor-laravel-rust`, intended to be a thin
adapter over the same contract, embedding the UI with `rust-embed`.

## What exists

```toml
[dependencies]
serde = { version = "1", features = ["derive"] }
serde_json = "1"
serde_yaml = "0.9"
rust-embed = "8"
regex = "1"
```

- `src/lib.rs` with the schema model (`Resource`, `Permissions`, `Navigation`,
  list and form schemas) mirroring `adapters/laravel-go` structurally.

## Status

Skeleton. The schema types exist, but there is no HTTP controller, no SQL
layer, no relation manager and no Builder yet. It is also not compiled in this
environment (no cargo toolchain installed).

The Go adapter remains the reference implementation.
