<script setup lang="ts">
const backends = [
  { name: "Laravel PHP", sub: "adapter", state: "partial", hint: "Blade + Inertia" },
  { name: "Laravel Go", sub: "adapter", state: "reference", hint: "net/http + go:embed" },
  { name: "Laravel Rust", sub: "adapter", state: "soon", hint: "planned: axum + Inertia", soon: true },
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
      <h2>Same UI. Any backend.</h2>
      <p>
        Quaestor is the October CMS-style admin for the whole Laravel family: the backend switches between Laravel PHP,
        Laravel Go and Laravel Rust, while the Inertia.js contract and the React UI stay identical. One set of YAML
        resources serves the same admin panel on every Laravel stack.
      </p>
    </div>

    <div class="qs-flow-grid">
      <div class="qs-flow-column qs-flow-backends">
        <div class="qs-flow-label">Backend switches</div>
        <div
          v-for="(b, i) in backends"
          :key="b.name"
          class="qs-backend"
          :class="{ 'qs-backend-soon': b.soon }"
          :style="{ '--i': i }"
        >
          <div class="qs-backend-main">
            <strong>{{ b.name }}</strong>
            <span class="qs-backend-sub">{{ b.sub }}</span>
          </div>
          <div class="qs-backend-meta">
            <span class="qs-badge" :class="`qs-badge-${b.state}`">{{ b.state }}</span>
            <span class="qs-backend-hint">{{ b.hint }}</span>
          </div>
        </div>
        <p class="qs-flow-note">
          Laravel Go is the reference adapter, Laravel PHP is partial, and Laravel Rust is coming soon - the UI and the
          Inertia.js contract are the same for all three.
        </p>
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
  margin: 4rem auto 0;
  max-width: 1152px;
  padding: 0 24px;
}

.qs-flow-head {
  max-width: 720px;
  margin-bottom: 1.5rem;
}

.qs-flow-head h2 {
  font-size: 1.6rem;
  font-weight: 650;
  letter-spacing: -0.02em;
  border-top: 0;
  padding-top: 0;
}

.qs-flow-head p {
  color: var(--vp-c-text-2);
  line-height: 1.65;
}

.qs-flow-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.05fr) auto minmax(0, 1fr) auto minmax(0, 0.75fr);
  align-items: center;
  gap: 0.75rem;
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
  font-size: 0.7rem;
  text-transform: uppercase;
  letter-spacing: 0.08em;
  color: var(--vp-c-text-3);
  margin-bottom: 0.6rem;
}

.qs-flow-arrow {
  color: var(--vp-c-text-3);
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
  animation: qs-cycle 9s ease-in-out infinite;
  animation-delay: calc(var(--i) * 3s);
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
  font-size: 0.75rem;
  color: var(--vp-c-text-3);
}

.qs-backend-meta {
  display: flex;
  align-items: center;
  gap: 0.45rem;
}

.qs-badge {
  font-size: 0.66rem;
  text-transform: uppercase;
  letter-spacing: 0.06em;
  border-radius: 999px;
  padding: 0.05rem 0.45rem;
  border: 1px solid currentColor;
}

.qs-badge-reference {
  color: #a8612a;
}

.qs-badge-partial {
  color: #b4432d;
}

.qs-badge-soon {
  color: var(--vp-c-text-3);
}

.qs-backend-soon {
  border-style: dashed;
  opacity: 0.75;
  animation: none;
}

.qs-flow-note {
  margin: 0.6rem 0 0;
  font-size: 0.75rem;
  line-height: 1.5;
  color: var(--vp-c-text-3);
}

.qs-stable {
  display: flex;
  flex-direction: column;
  gap: 0.1rem;
  border-left: 3px solid var(--vp-c-brand-1);
  border-radius: 6px;
  padding: 0.45rem 0.6rem;
  margin-bottom: 0.5rem;
  background: var(--vp-c-bg-soft);
}

.qs-stable:last-child {
  margin-bottom: 0;
}

.qs-stable span,
.qs-result span {
  font-size: 0.75rem;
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

/* One backend highlighted at a time: the adapter cycles, the UI does not. */
@keyframes qs-cycle {
  0%,
  30% {
    border-color: var(--vp-c-brand-2);
    background: var(--vp-c-bg-elv);
  }
  34%,
  100% {
    border-color: var(--vp-c-divider);
    background: var(--vp-c-bg-soft);
  }
}

@media (prefers-reduced-motion: reduce) {
  .qs-backend {
    animation: none;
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
