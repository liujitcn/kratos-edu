<template><QuestionList :audit="true" /></template>
<script setup lang="ts">
import QuestionList from "../components/QuestionList.vue";
defineOptions({ name: "QuestionReview", inheritAttrs: false });
</script>
