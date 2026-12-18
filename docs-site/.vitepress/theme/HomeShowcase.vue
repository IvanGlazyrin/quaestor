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
        <div class="qs-toolbar">
          <strong>Todos</strong>
          <span class="qs-btn">Create</span>
        </div>
        <div class="qs-search">Search…</div>
        <table>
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
      </div>
    </div>
  </section>
</template>

<style scoped>
.qs-showcase {
  margin: 3.5rem auto 0;
  max-width: 1152px;
  padding: 0 24px;
}

.qs-head {
  max-width: 640px;
  margin-bottom: 1.5rem;
}

.qs-head h2 {
  font-size: 1.6rem;
  font-weight: 650;
  letter-spacing: -0.02em;
  border-top: 0;
  padding-top: 0;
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

@media (max-width: 860px) {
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
  background: #b4432d;
  color: #fff8f0;
  border-radius: 8px;
  padding: 0.3rem 0.7rem;
  font-size: 0.78rem;
}

.qs-search {
  margin: 0.3rem 0.9rem 0.7rem;
  padding: 0.35rem 0.6rem;
  border: 1px solid var(--vp-c-border);
  border-radius: 8px;
  color: var(--vp-c-text-3);
  font-size: 0.8rem;
}

.qs-ui table {
  width: calc(100% - 1.8rem);
  margin: 0 0.9rem;
  border-collapse: collapse;
  font-size: 0.83rem;
}

.qs-ui th {
  text-align: left;
  color: var(--vp-c-text-3);
  font-weight: 500;
  padding: 0.35rem 0.4rem;
  border-bottom: 1px solid var(--vp-c-divider);
  background: transparent;
}

.qs-ui td {
  padding: 0.4rem;
  border-bottom: 1px solid var(--vp-c-divider);
}

.qs-ui tr:last-child td {
  border-bottom: 0;
}

.qs-switch {
  display: inline-block;
  width: 26px;
  height: 15px;
  border-radius: 999px;
  background: var(--vp-c-border);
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
  background: var(--vp-c-bg);
}

.qs-switch.on {
  background: #6b7f4b;
}

.qs-switch.on::after {
  left: 13px;
}
</style>
