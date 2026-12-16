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

## Usage

The crate exposes the pieces below the HTTP layer: schema loading, whitelisted
SQL building, an Inertia page struct and permission lookup.

```rust
use quaestor_laravel_rust::{
    build_select, inertia_page, permission_key, ListQuery, SchemaLoader,
};

fn main() -> Result<(), Box<dyn std::error::Error>> {
    // true = dev mode (get() re-scans the directory on each access)
    let loader = SchemaLoader::new("admin/resources", true);
    let resources = loader.load()?; // parse + validate every *.yaml / *.yml
    println!("{} resources loaded", resources.len());

    let todos = loader.get("todos")?.expect("todos.yaml");

    let q = ListQuery { page: 1, per_page: 15, dir: "asc".into(), ..Default::default() };
    let (sql, count_sql, bindings, _count_bindings) = build_select(&todos, &q);
    println!("{sql}\n{count_sql}\n{bindings:?}");

    let page = inertia_page("ResourceIndex", serde_json::json!({ "records": [] }), "/admin/todos");
    println!("{}", serde_json::to_string(&page)?);

    if let Some(perm) = permission_key(&todos, "manage") {
        println!("manage requires: {perm}");
    }
    Ok(())
}
```

There is no HTTP controller to start yet - this example only wires the parts
that exist.

## Status

Skeleton. The schema types and a whitelisted SQL builder (`build_select`) exist,
but there is no HTTP controller, no relation manager and no Builder yet. It is
also not compiled in this environment (no cargo toolchain installed).

The Go adapter remains the reference implementation.
