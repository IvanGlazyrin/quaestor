<script setup lang="ts">
import { useData } from "vitepress";
import DefaultTheme from "vitepress/theme";
import BackendFlow from "./BackendFlow.vue";
import HomeShowcase from "./HomeShowcase.vue";

const { Layout } = DefaultTheme;
const { frontmatter } = useData();
</script>

<template>
  <Layout>
    <!-- Home page only: the showcase and the backend flow sit right after the hero,
         before the features section, outside the .vp-doc content wrapper. -->
    <template #home-hero-after>
      <template v-if="frontmatter.layout === 'home'">
        <HomeShowcase />
        <BackendFlow />
      </template>
    </template>
  </Layout>
</template>
