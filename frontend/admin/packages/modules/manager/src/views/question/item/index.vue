<template><QuestionList :audit="false" /></template>
<script setup lang="ts">
import QuestionList from "../components/QuestionList.vue";
defineOptions({ name: "QuestionItem", inheritAttrs: false });
</script>
