<template><Candidates :key="route.fullPath" /></template>
<script setup lang="ts">
import Candidates from "../components/Candidates.vue";
defineOptions({ name: "ExamCandidates", inheritAttrs: false });
const route = useRoute();
</script>
