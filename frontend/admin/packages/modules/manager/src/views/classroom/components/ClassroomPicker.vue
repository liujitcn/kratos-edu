<template>
  <div class="card classroom-bar">
    <ClassroomCampusSelect v-model="campusScope" :campuses="campuses" style="width: 200px" />
    <el-select
      v-model="selected"
      filterable
      :disabled="!rooms.length"
      :placeholder="t('manager.classroom.choose')"
      :aria-label="t('manager.classroom.choose')"
      style="width: 230px"
    >
      <el-option v-for="item in rooms" :key="item.id" :value="item.id" :label="item.name" />
    </el-select>
    <template v-if="room">
      <el-tag :type="room.role === 1 ? 'primary' : 'info'">{{
        room.role === 1 ? t("manager.classroom.owner") : t("manager.classroom.teacher")
      }}</el-tag>
      <el-tag v-if="room.is_head_teacher" type="success">{{ t("manager.classroom.head") }}</el-tag>
      <slot />
    </template>
  </div>
</template>
<script setup lang="ts">
import { computed } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import type { ClassroomCampus, ClassroomInfo } from "@manager/admin-module/rpc/manager/admin/v1/classroom_info";
import ClassroomCampusSelect from "./ClassroomCampusSelect.vue";

const props = defineProps<{ rooms: ClassroomInfo[]; campuses: ClassroomCampus[] }>();
const selected = defineModel<string>({ required: true });
const campusScope = defineModel<string>("campusScope");
const room = computed(() => props.rooms.find(item => item.id === selected.value));
</script>
<style scoped lang="scss">
.classroom-bar {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  padding: 14px 18px;
  margin-bottom: 12px;
  flex-shrink: 0;
}
</style>
