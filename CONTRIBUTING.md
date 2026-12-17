# Contributing

## Prerequisites

- **Node.js 20+** and npm - UI (`@quaestor/ui`), spec, docs site and widget demo.
- **Go 1.27** - the reference adapter in `adapters/laravel-go`.

## Windows (PowerShell)

`npm.ps1` / `npx.ps1` are blocked by the default execution policy. Use the
command wrappers instead:

```powershell
npm.cmd install
npm.cmd test
npx.cmd vitepress build docs-site
```

The same applies to every script invoked through `npm` / `npx`.

## Setup

```bash
npm install
npm run docs:dev   # documentation site (builds the widget demo first)
```

## Quality gates

Run from the repository root before a wave is committed:

- `npm run typecheck` - TS strict across all workspaces
- `npm test` - vitest (UI); new behavior needs new tests (TDD: the test fails
  before the fix)
- `npm run build:ui` - vite build
- `npm run check:go-assets` - the UI bundle embedded by the Go adapter is
  current (after UI changes run `npm run build:go-assets` and commit the dist)
- `go test ./...` in `adapters/laravel-go`
- `go vet ./...` in `adapters/laravel-go`
- `npm run docs:build` when `docs-site/` changed

`npm run build` builds every workspace; `npm run build:ui` builds
`@quaestor/ui` - the root `prebuild:ui` hook rebuilds `@quaestor/spec` first.

## Agent workflow

This repository uses a multi-agent wave workflow (canon:
`WORKFLOW_TEMPLATE.md`). Agents and subagents do **not** run `git commit`,
`git push` or `git tag` - the coordinator integrates and commits. Stay inside
your assigned file locks.

## Release checklist

1. All quality gates above pass on the release commit.
2. Tag the Go submodule before publishing - `go get` resolves
   `github.com/IvanGlazyrin/quaestor/adapters/laravel-go` only from a matching
   submodule tag:
   `git tag adapters/laravel-go/vX.Y.Z && git push origin adapters/laravel-go/vX.Y.Z`
3. Bump versions (`adapters/laravel-go` module, `spec`, `@quaestor/ui`) and note
   the changes in `DEVLOG.md`.
