<template><Queue :key="route.fullPath" result /></template>
<script setup lang="ts">
import Queue from "../components/Queue.vue";
defineOptions({ name: "AnswerResult", inheritAttrs: false });
const route = useRoute();
</script>
