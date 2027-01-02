<template>
  <TeachingReport mode="desk" :key="route.fullPath" />
</template>

<script setup lang="ts">
import TeachingReport from "../components/TeachingReport.vue";

defineOptions({ name: "ReportDesk", inheritAttrs: false });
const route = useRoute();
</script>
