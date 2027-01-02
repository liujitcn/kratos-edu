<template><SheetEditor :key="route.fullPath" paper /></template>
<script setup lang="ts">
import SheetEditor from "../../homework/components/SheetEditor.vue";
defineOptions({ name: "ExamCompose", inheritAttrs: false });
const route = useRoute();
</script>
