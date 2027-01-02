<template><Receipts :key="route.fullPath" /></template>
<script setup lang="ts">
import Receipts from "../components/Receipts.vue";
defineOptions({ name: "HomeworkDetail", inheritAttrs: false });
const route = useRoute();
</script>
