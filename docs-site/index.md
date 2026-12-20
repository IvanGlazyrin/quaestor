---
layout: home
titleTemplate: false
title: Quaestor - Schema-driven admin for Laravel PHP, Go and Rust
description: "Schema-driven admin panel for Laravel PHP, Go and Rust in the style of October CMS: one YAML resource gives a full CRUD UI + API with React and Inertia.js."

hero:
  name: Quaestor
  text: Schema-driven admin panel
  tagline: Laravel / October CMS-style admin from one YAML file per resource - full CRUD UI + API. The React + Inertia.js UI stays the same while the backend switches between Laravel PHP, Laravel Go and Laravel Rust.
  image:
    src: /logo.svg
    alt: Quaestor
  actions:
    - theme: brand
      text: Get started
      link: /getting-started
    - theme: alt
      text: Widgets
      link: /widgets
    - theme: alt
      text: GitHub
      link: https://github.com/IvanGlazyrin/quaestor

features:
  - icon: 📜
    title: Contract first
    details: One TypeScript contract and JSON Schema define every resource, list and form prop - the UI never depends on a backend language.
  - icon: 🧩
    title: 44 built-in widgets
    details: Text, choice, date/time, relations, repeaters, nested forms, rich content and October-compatible aliases - extendable with custom widgets.
  - icon: 🛡️
    title: Whitelisted SQL
    details: Table, column, sort and filter names come from trusted YAML and are identifier-checked; every value is a bound parameter.
  - icon: ⚙️
    title: Laravel PHP, Go and Rust
    details: CRUD controller, permissions, hooks, uploads, relation and pivot manager, CSV import/export, i18n and a dev-only Builder - the Go adapter is the reference, with Laravel PHP (partial) and Laravel Rust (skeleton) alongside.
  - icon: 🚀
    title: One YAML, full CRUD
    details: Add a resource file and get list, create, edit, preview, filters, search, sorting and pagination - no controller, no React.
  - icon: 🎨
    title: shadcn/ui
    details: Every base control comes from shadcn/ui, so the panel fits your design system out of the box.
  - icon: 🧱
    title: Laravel / October-style DX
    details: Resource YAML, fields, filters, relations and widget aliases follow October CMS (Laravel) conventions - the same developer experience on Laravel PHP, Laravel Go and Laravel Rust.
---

<HomeShowcase />

<BackendFlow />

## What is Quaestor?

Quaestor is a universal admin panel and YAML CRUD generator built around
declarative resource schemas. A backend adapter reads
`admin/resources/*.yaml`, validates it against `spec/resource.schema.json`,
generates whitelisted SQL and renders the same React UI through Inertia props

- the frontend stays completely language-agnostic.

- **Spec** (`spec/`) - the shared TypeScript contract and JSON Schema.
- **UI core** (`packages/ui/`, `@quaestor/ui`) - React + shadcn/ui + Inertia,
  importable as a library entry inside the workspace (the package is private,
  not published) and embeddable as a static bundle for backends.
- **Adapters** (`adapters/`) - Laravel Go (reference), Laravel PHP (partial)
  and Laravel Rust (skeleton, experimental) implementations of the same
  contract.

Ready to build your first admin? Start with [Getting started](/getting-started),
then dive into the [Widgets](/widgets) reference.

---

<small>More projects: <a href="https://ivanglazyrin.github.io/adonis-ai-kit/" target="_blank" rel="noopener noreferrer">Adonis AI Kit</a>.</small>
