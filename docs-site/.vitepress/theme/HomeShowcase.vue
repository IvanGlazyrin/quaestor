<script setup lang="ts">
const yaml = `resource: todos
table: todos
label: Todos
permissions:
  view: todos.view
  manage: todos.manage

list:
  columns:
    - { name: title, type: text }
    - { name: is_done, type: switch }

form:
  fields:
    title: { type: text, rules: required }
    is_done: { type: switch }`;

const rows = [
  { id: 1, title: "Write the docs", done: true },
  { id: 2, title: "Ship Quaestor", done: false },
  { id: 3, title: "Add a resource", done: false },
];
</script>

<template>
  <section class="qs-showcase">
    <div class="qs-head">
      <h2>One YAML file. A whole admin.</h2>
      <p>
        Declare a resource once - Quaestor renders the list, the form, the filters and the API routes. Your schema stays
        in the repository, never in the database.
      </p>
    </div>

    <div class="qs-grid">
      <div class="qs-pane qs-code">
        <div class="qs-pane-title"><span class="qs-dot" />admin/resources/todos.yaml</div>
        <pre><code>{{ yaml }}</code></pre>
      </div>

      <div class="qs-pane qs-ui">
        <div class="qs-pane-title"><span class="qs-dot qs-dot-olive" />/admin/todos</div>
        <div class="qs-toolbar" aria-hidden="true">
          <strong>Todos</strong>
          <span class="qs-btn">Create</span>
        </div>
        <div class="qs-search" aria-hidden="true">Search…</div>
        <div class="qs-filters" aria-hidden="true">
          <span class="qs-chip">Done: off <span class="qs-chip-x">×</span></span>
          <span class="qs-chip qs-chip-add">+ Filter</span>
        </div>
        <p class="qs-sr-only">Mock preview of the Todos admin: a table with ID, title and done columns.</p>
        <table aria-hidden="true">
          <thead>
            <tr>
              <th>ID</th>
              <th>Title</th>
              <th>Done</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in rows" :key="row.id">
              <td>{{ row.id }}</td>
              <td>{{ row.title }}</td>
              <td><span :class="['qs-switch', { on: row.done }]" /></td>
            </tr>
          </tbody>
        </table>
        <div class="qs-table-footer" aria-hidden="true">
          <span>3 rows · 1-3 of 3</span>
          <span class="qs-pager">
            <span class="qs-pager-btn">‹</span>
            <span class="qs-pager-btn">›</span>
          </span>
        </div>
      </div>
    </div>
  </section>
</template>

<style scoped>
.qs-showcase {
  /* Same content box as VPHero/VPFeatures/.vp-doc.container on the home page:
     max-width 1280px with the theme's 24/48/64px responsive padding => 1152px content. */
  margin: 4rem auto 0;
  width: 100%;
  max-width: 1280px;
  padding: 0 24px;
}

@media (min-width: 640px) {
  .qs-showcase {
    padding: 0 48px;
  }
}

@media (min-width: 960px) {
  .qs-showcase {
    padding: 0 64px;
  }
}

.qs-head {
  max-width: 640px;
  margin-bottom: 1.5rem;
}

.qs-head h2 {
  font-size: 1.6rem;
  font-weight: 650;
  letter-spacing: -0.02em;
}

.qs-head p {
  color: var(--vp-c-text-2);
  line-height: 1.65;
}

.qs-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 1rem;
}

@media (max-width: 960px) {
  .qs-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}

.qs-pane {
  border: 1px solid var(--vp-c-divider);
  border-radius: 14px;
  overflow: hidden;
  background: var(--vp-c-bg-elv);
  box-shadow: 0 18px 40px -30px rgba(120, 60, 20, 0.35);
}

.qs-pane-title {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  padding: 0.6rem 0.9rem;
  border-bottom: 1px solid var(--vp-c-divider);
  background: var(--vp-c-bg-soft);
  font-size: 0.78rem;
  color: var(--vp-c-text-2);
  font-family: var(--vp-font-family-mono);
}

.qs-dot {
  width: 9px;
  height: 9px;
  border-radius: 999px;
  background: #b4432d;
}

.qs-dot-olive {
  background: #6b7f4b;
}

.qs-code pre {
  margin: 0;
  padding: 1rem;
  overflow: auto;
  font-size: 0.8rem;
  line-height: 1.6;
  background: transparent;
}

.qs-code code {
  font-family: var(--vp-font-family-mono);
  color: var(--vp-c-text-1);
}

.qs-ui {
  padding-bottom: 0.4rem;
}

.qs-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0.85rem 0.9rem 0.4rem;
  font-size: 0.95rem;
}

.qs-btn {
  display: inline-flex;
  align-items: center;
  min-height: 30px;
  background: #b4432d;
  color: #fff8f0;
  border-radius: 8px;
  padding: 0.3rem 0.7rem;
  font-size: 0.85rem;
}

.qs-search {
  display: flex;
  align-items: center;
  min-height: 30px;
  margin: 0.3rem 0.9rem 0.7rem;
  padding: 0.35rem 0.6rem;
  border: 1px solid var(--vp-c-border);
  border-radius: 8px;
  color: var(--vp-c-text-3);
  font-size: 0.85rem;
}

.qs-sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  margin: -1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
  border: 0;
}

.qs-ui table {
  width: calc(100% - 1.8rem);
  margin: 0 0.9rem;
  border-collapse: collapse;
  font-size: 0.83rem;
}

.qs-filters {
  display: flex;
  gap: 0.4rem;
  margin: 0 0.9rem 0.6rem;
}

.qs-chip {
  display: inline-flex;
  align-items: center;
  gap: 0.3rem;
  border: 1px solid var(--vp-c-border);
  border-radius: 999px;
  padding: 0.1rem 0.55rem;
  font-size: 0.75rem;
  color: var(--vp-c-text-2);
  background: var(--vp-c-bg);
}

.qs-chip-add {
  border-style: dashed;
  color: var(--vp-c-text-3);
}

.qs-table-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin: 0.5rem 0.9rem 0.2rem;
  font-size: 0.75rem;
  color: var(--vp-c-text-3);
}

.qs-pager {
  display: inline-flex;
  gap: 0.25rem;
}

.qs-pager-btn {
  border: 1px solid var(--vp-c-border);
  border-radius: 6px;
  padding: 0 0.35rem;
  line-height: 1.4;
}

/* Reset the global .vp-doc table styles: this is a mock UI, not prose. */
.qs-ui tr {
  background: transparent;
  border: 0;
}

.qs-ui th,
.qs-ui td {
  border: 0;
  border-bottom: 1px solid var(--vp-c-divider);
  font-size: 0.83rem;
}

.qs-ui th {
  text-align: left;
  color: var(--vp-c-text-3);
  font-weight: 500;
  padding: 0.35rem 0.4rem;
  background: transparent;
}

.qs-ui td {
  padding: 0.4rem;
}

.qs-ui tr:last-child td {
  border-bottom: 0;
}

.qs-switch {
  display: inline-block;
  width: 26px;
  height: 15px;
  border-radius: 999px;
  background: #9c8a72;
  position: relative;
}

.qs-switch::after {
  content: "";
  position: absolute;
  top: 2px;
  left: 2px;
  width: 11px;
  height: 11px;
  border-radius: 999px;
  background: #fffdf8;
}

.dark .qs-switch {
  background: #7a6a57;
}

.dark .qs-switch::after {
  background: #fffdf8;
}

.qs-switch.on {
  background: #6b7f4b;
}

.dark .qs-switch.on::after {
  /* Same polarity as the light theme: the knob stays light on the olive track (4.34:1). */
  background: #fffdf8;
}

.qs-switch.on::after {
  left: 13px;
}
</style>
