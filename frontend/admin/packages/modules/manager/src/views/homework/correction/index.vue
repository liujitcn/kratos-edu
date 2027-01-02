<template><Receipts :key="route.fullPath" correction /></template>
<script setup lang="ts">
import Receipts from "../components/Receipts.vue";
defineOptions({ name: "HomeworkCorrection", inheritAttrs: false });
const route = useRoute();
</script>
