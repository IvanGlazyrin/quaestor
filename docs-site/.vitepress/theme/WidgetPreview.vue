<script setup lang="ts">
import { withBase } from "vitepress";

const props = withDefaults(defineProps<{ height?: string; title?: string; page?: string }>(), {
  height: "820px",
  title: "Live preview",
  page: "/widget-demo/demo/index.html",
});

const src = withBase(props.page);
</script>

<template>
  <div class="widget-preview">
    <iframe :src="src" :title="title" :style="{ height }" loading="lazy" />
  </div>
</template>

<style scoped>
.widget-preview {
  margin: 1.5rem 0;
  border: 1px solid var(--vp-c-divider);
  border-radius: 12px;
  overflow: hidden;
  background: var(--vp-c-bg-soft);
  box-shadow: 0 10px 30px -18px rgba(0, 0, 0, 0.35);
}

.widget-preview iframe {
  display: block;
  width: 100%;
  border: 0;
  background: #fff;
}
</style>
