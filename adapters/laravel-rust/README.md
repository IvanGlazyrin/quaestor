# laravel-rust adapter

**Phase 4.** Thin Laravel Rust adapter implementing the same
[`spec/inertia-contract.ts`](../../spec/inertia-contract.ts).

What the crate actually contains (`src/lib.rs`):

- the schema model (`Resource`, `Permissions`, `Navigation`, list/form schemas)
  and `SchemaLoader` for `admin/resources/*.yaml`
- schema validation (`validate_resource`, identifier checks)
- a whitelisted, parameterized SQL builder (`build_select`, `is_sortable`)
- the Inertia page envelope (`inertia_page`) and permission-key lookup
  (`permission_key`)
- UI assets via `rust-embed` (`UiAssets`) and an `admin_install` helper

There is no HTTP controller, no upload endpoint, no permission middleware and
no relation manager or Builder yet - it is a skeleton below the HTTP layer. See
[docs-site/adapters-rust.md](../../docs-site/adapters-rust.md) for details.

The reference implementation is `../laravel-go`.
