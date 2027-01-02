<template><Candidates :key="route.fullPath" result /></template>
<script setup lang="ts">
import Candidates from "../components/Candidates.vue";
defineOptions({ name: "ExamResult", inheritAttrs: false });
const route = useRoute();
</script>
