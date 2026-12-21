<script setup lang="ts">
import { withBase } from "vitepress";

const backends = [
  {
    name: "Laravel PHP",
    sub: "adapter",
    state: "partial",
    hint: "Blade + Inertia",
    href: "/adapters-php.html",
    delay: 1,
  },
  {
    name: "Laravel Go",
    sub: "adapter",
    state: "reference",
    hint: "net/http + go:embed",
    href: "/adapters-go.html",
    delay: 0,
  },
  {
    name: "Laravel Rust",
    sub: "adapter",
    state: "soon",
    hint: "planned: axum + Inertia",
    soon: true,
    href: "/adapters-rust.html",
    delay: 2,
  },
];
const stable = [
  { name: "spec/", sub: "resource.schema.json - the shared contract" },
  { name: "Inertia.js", sub: "page props, unchanged between backends" },
  { name: "@quaestor/ui", sub: "React + shadcn/ui - the same admin" },
];
</script>

<template>
  <section class="qs-flow">
    <div class="qs-flow-head">
      <h2>Same UI. Swap the backend.</h2>
      <p>
        The backend switches between PHP, Go and (soon) Rust, while one set of YAML resources, the Inertia.js contract
        and the React UI stay identical.
      </p>
    </div>

    <div class="qs-flow-grid">
      <div class="qs-flow-column qs-flow-backends">
        <div class="qs-flow-label">Backend switches</div>
        <a
          v-for="b in backends"
          :key="b.name"
          :href="withBase(b.href)"
          class="qs-backend"
          :class="{ 'qs-backend-soon': b.soon, 'qs-backend-active': b.state === 'reference' }"
          :style="{ '--i': b.delay }"
        >
          <span class="qs-backend-main">
            <strong>{{ b.name }}</strong>
            <span class="qs-backend-sub">{{ b.sub }}</span>
          </span>
          <span class="qs-backend-meta">
            <span class="qs-badge" :class="`qs-badge-${b.state}`">{{ b.state }}</span>
            <span class="qs-backend-hint">{{ b.hint }}</span>
          </span>
        </a>
      </div>

      <div class="qs-flow-arrow" aria-hidden="true">→</div>

      <div class="qs-flow-column qs-flow-stable">
        <div class="qs-flow-label">Stays the same</div>
        <div v-for="s in stable" :key="s.name" class="qs-stable">
          <strong>{{ s.name }}</strong>
          <span>{{ s.sub }}</span>
        </div>
      </div>

      <div class="qs-flow-arrow" aria-hidden="true">→</div>

      <div class="qs-flow-column qs-flow-result">
        <div class="qs-flow-label">Result</div>
        <div class="qs-result">
          <strong>/admin/todos</strong>
          <span>list · form · filters · API</span>
        </div>
      </div>
    </div>
  </section>
</template>

<style scoped>
.qs-flow {
  /* Same content box as VPHero/VPFeatures/.vp-doc.container on the home page:
     max-width 1280px with the theme's 24/48/64px responsive padding => 1152px content. */
  margin: 4rem auto 0;
  width: 100%;
  max-width: 1280px;
  padding: 0 24px;
}

@media (min-width: 640px) {
  .qs-flow {
    padding: 0 48px;
  }
}

@media (min-width: 960px) {
  .qs-flow {
    padding: 0 64px;
  }
}

.qs-flow-head {
  max-width: 720px;
  margin-bottom: 1.5rem;
}

.qs-flow-head h2 {
  font-size: 1.6rem;
  font-weight: 650;
  letter-spacing: -0.02em;
}

.qs-flow-head p {
  color: var(--vp-c-text-2);
  line-height: 1.65;
}

.qs-flow-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.05fr) auto minmax(0, 1fr) auto minmax(0, 0.75fr);
  align-items: center;
  gap: 1rem;
}

.qs-flow-column {
  border: 1px solid var(--vp-c-divider);
  border-radius: 14px;
  padding: 0.9rem;
  background: var(--vp-c-bg-elv);
  box-shadow: 0 18px 40px -30px rgba(120, 60, 20, 0.35);
}

.qs-flow-stable {
  border-color: var(--vp-c-brand-2);
  box-shadow: 0 18px 44px -26px rgba(180, 67, 45, 0.45);
}

.qs-flow-label {
  font-size: 0.72rem;
  text-transform: uppercase;
  letter-spacing: 0.08em;
  color: var(--vp-c-text-3);
  margin-bottom: 0.6rem;
}

.qs-flow-arrow {
  color: var(--vp-c-brand-2);
  font-size: 1.1rem;
}

.qs-backend {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  border: 1px solid var(--vp-c-divider);
  border-radius: 10px;
  padding: 0.55rem 0.7rem;
  margin-bottom: 0.5rem;
  background: var(--vp-c-bg-soft);
  color: inherit;
  text-decoration: none;
  animation: qs-cycle 6s ease-in-out infinite;
  /* Negative delay starts PHP half a cycle in (dim), so the Go -> PHP handoff
     is a crossfade instead of a jump from the default styles. */
  animation-delay: calc(var(--i) * -3s);
}

.qs-backend:hover {
  /* A ring instead of border-color: the running animation owns border-color
     and would override a plain hover rule. */
  box-shadow: 0 0 0 2px var(--vp-c-brand-2);
}

/* Keep a real outline: box-shadow disappears in forced-colors mode. */
.qs-backend:focus-visible {
  outline: 2px solid var(--vp-c-brand-2);
  outline-offset: 2px;
}

.qs-backend:last-child {
  margin-bottom: 0;
}

.qs-backend-main {
  display: flex;
  align-items: baseline;
  gap: 0.45rem;
}

.qs-backend-sub,
.qs-backend-hint {
  font-size: 0.8125rem;
  color: var(--vp-c-text-3);
}

.qs-backend-meta {
  display: flex;
  align-items: center;
  gap: 0.45rem;
}

.qs-badge {
  font-size: 0.72rem;
  text-transform: uppercase;
  letter-spacing: 0.06em;
  border-radius: 999px;
  padding: 0.05rem 0.45rem;
  border: 1px solid currentColor;
}

.qs-badge-reference {
  color: var(--qs-badge-ref);
}

.qs-badge-partial {
  color: var(--qs-badge-part);
}

.qs-badge-soon {
  color: var(--vp-c-text-3);
}

.qs-backend-soon {
  /* Inactive = dashed outline + muted text, never reduced opacity:
     text-3 keeps >= 5:1 contrast in both themes. */
  border-style: dashed;
  border-color: var(--vp-c-border);
  background: transparent;
  color: var(--vp-c-text-3);
  animation: none;
}

.qs-stable {
  display: flex;
  flex-direction: column;
  gap: 0.1rem;
  border-left: 3px solid var(--vp-c-brand-1);
  border-radius: 10px;
  padding: 0.45rem 0.6rem;
  margin-bottom: 0.5rem;
  background: var(--vp-c-bg-soft);
}

.qs-stable:last-child {
  margin-bottom: 0;
}

.qs-stable span,
.qs-result span {
  font-size: 0.8125rem;
  color: var(--vp-c-text-3);
}

.qs-result {
  display: flex;
  flex-direction: column;
  gap: 0.2rem;
  font-family: var(--vp-font-family-mono);
  font-size: 0.85rem;
  border: 1px dashed var(--vp-c-divider);
  border-radius: 10px;
  padding: 0.6rem 0.7rem;
  background: var(--vp-c-bg-soft);
}

/* One backend highlighted at a time: the adapter cycles, the UI does not.
   Symmetric pulse: bright at 0%, dim at 50%, bright again at 100%.
   Go (reference) starts at 0, PHP is offset by half a cycle via a negative delay. */
@keyframes qs-cycle {
  0%,
  100% {
    border-color: var(--vp-c-brand-2);
    background: var(--vp-c-bg-elv);
  }
  50% {
    border-color: var(--vp-c-divider);
    background: var(--vp-c-bg-soft);
  }
}

@media (prefers-reduced-motion: reduce) {
  .qs-backend {
    animation: none;
  }

  .qs-backend-active {
    border-color: var(--vp-c-brand-2);
    background: var(--vp-c-bg-elv);
  }
}

@media (max-width: 860px) {
  .qs-flow-grid {
    grid-template-columns: minmax(0, 1fr);
  }

  .qs-flow-arrow {
    transform: rotate(90deg);
    justify-self: center;
  }
}
</style>
