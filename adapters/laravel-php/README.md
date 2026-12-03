# laravel-php adapter

**Phase 4.** Thin Laravel PHP adapter implementing the same
[`spec/inertia-contract.ts`](../../spec/inertia-contract.ts).

- Parses `admin/resources/*.yaml`, validates against `spec/resource.schema.json`
- Safe whitelisted query builder (no raw HTTP into SQL), parameterized
- Universal CRUD controller -> Inertia `ResourceIndex` / `ResourceForm`
- `ExtendForm` / `ExtendList` hooks, string-permission middleware
- `POST /admin/upload`, publishes UI to `public/vendor` (`vendor:publish`, `admin:install`)

Not implemented yet; reference implementation is `../laravel-go`.
