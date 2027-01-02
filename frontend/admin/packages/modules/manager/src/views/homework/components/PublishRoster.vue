<template>
  <el-form-item :label="t('manager.teaching.range')">
    <el-select v-model="specific" @change="selected = []"
      ><el-option :label="t('manager.teaching.whole')" :value="false" /><el-option
        :label="t('manager.teaching.selected')"
        :value="true"
    /></el-select>
  </el-form-item>
  <el-form-item v-if="specific" :label="t('manager.teaching.student')">
    <el-select v-model="selected" multiple filterable collapse-tags collapse-tags-tooltip
      ><el-option v-for="r in students" :key="r.id" :value="r.id" :label="r.roster_no + ' · ' + r.display_name"
    /></el-select>
  </el-form-item>
  <el-descriptions :column="1" border>
    <el-descriptions-item :label="t('manager.teaching.count')">{{ targets.length }}</el-descriptions-item>
    <el-descriptions-item :label="t('manager.teaching.notified')">{{
      targets.reduce((sum, r) => sum + r.guardian_count, 0)
    }}</el-descriptions-item>
    <el-descriptions-item :label="t('manager.teaching.offline')">{{
      targets.filter(r => !r.guardian_count).length
    }}</el-descriptions-item>
  </el-descriptions>
</template>
<script setup lang="ts">
import { defClassroomStudentService } from "@manager/admin-module/api/manager/admin/v1/classroom_student";
import { computed, watch, ref } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import type { RosterStudent } from "@manager/admin-module/rpc/manager/admin/v1/classroom_student";
import { loadPages } from "../common";
const props = defineProps<{ classroom: string; initial?: string }>();
const selected = defineModel<string[]>({ required: true });
const specific = ref(!!props.initial);
const students = ref<RosterStudent[]>([]);
const targets = computed(() => (specific.value ? students.value.filter(r => selected.value.includes(r.id)) : students.value));
watch(
  () => props.classroom,
  async id => {
    selected.value = [];
    students.value = [];
    if (!id) return;
    const list = await loadPages(page_num =>
      defClassroomStudentService.PageRoster({ id, page_num, page_size: 100, display_name: "", roster_no: "", status: 1 })
    );
    if (id === props.classroom) {
      students.value = list;
      if (props.initial && list.some(x => x.id === props.initial)) selected.value = [props.initial];
    }
  },
  { immediate: true }
);
defineExpose({ count: computed(() => targets.value.length) });
</script>
