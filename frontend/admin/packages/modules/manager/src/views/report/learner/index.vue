<template>
  <TeachingReport mode="learner" :key="route.fullPath" />
</template>

<script setup lang="ts">
import TeachingReport from "../components/TeachingReport.vue";

defineOptions({ name: "ReportLearner", inheritAttrs: false });
const route = useRoute();
</script>
