<template>
  <TeachingReport mode="class" :key="route.fullPath" />
</template>

<script setup lang="ts">
import TeachingReport from "../components/TeachingReport.vue";

defineOptions({ name: "ReportClass", inheritAttrs: false });
const route = useRoute();
</script>
