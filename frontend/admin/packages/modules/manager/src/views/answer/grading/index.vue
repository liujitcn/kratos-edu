<template><Queue :key="route.fullPath" /></template>
<script setup lang="ts">
import Queue from "../components/Queue.vue";
defineOptions({ name: "AnswerGrading", inheritAttrs: false });
const route = useRoute();
</script>
