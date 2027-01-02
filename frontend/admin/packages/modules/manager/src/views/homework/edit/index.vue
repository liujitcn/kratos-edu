<template><SheetEditor :key="route.fullPath" /></template>
<script setup lang="ts">
import SheetEditor from "../components/SheetEditor.vue";
defineOptions({ name: "HomeworkEdit", inheritAttrs: false });
const route = useRoute();
</script>
