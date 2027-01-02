<template>
  <div class="table-box">
    <ClassroomPicker v-model="roomId" v-model:campus-scope="campusScope" :campuses="campuses" :rooms="rooms">
      <el-select
        v-if="manager"
        v-model="studentId"
        :loading="loading"
        filterable
        :placeholder="t('manager.classroom.match')"
        style="width: 245px"
      >
        <el-option v-for="row in students" :key="row.id" :value="row.id" :label="row.roster_no + ' · ' + row.display_name" />
      </el-select>
    </ClassroomPicker>
    <el-alert v-if="room && !manager" :title="t('manager.classroom.denied')" type="warning" :closable="false" />
    <ProTable
      v-else-if="ready && (!room || studentId)"
      :key="roomId + '-' + studentId"
      ref="table"
      row-key="id"
      :columns="columns"
      :header-actions="headerActions"
      :request-api="manager && studentId ? requestGuardianTable : undefined"
      :pagination="false"
    />
    <el-empty v-else-if="manager && !loading" class="card" :description="t('manager.classroom.match')" />
    <FormDialog
      v-model="visible"
      :title="t('manager.classroom.revoke')"
      :confirm-text="t('manager.classroom.revoke')"
      :confirm-loading="saving"
      :model="form"
      :fields="fields"
      :form-props="{ disabled: saving }"
      label-position="top"
      destroy-on-close
      @confirm="revoke"
      @closed="form.reason = ''"
    />
  </div>
</template>
<script setup lang="ts">
import { defClassroomGuardianService } from "@manager/admin-module/api/manager/admin/v1/classroom_guardian";
import { computed, reactive, ref, watch } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import { useAuthButtons } from "@liujitcn/kratos-admin-core/auth";
import FormDialog from "@liujitcn/kratos-admin-core/components/Dialog/FormDialog.vue";
import type { ProFormField } from "@liujitcn/kratos-admin-core/components/ProForm/interface";
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import type { ColumnProps, HeaderActionProps, ProTableInstance } from "@liujitcn/kratos-admin-core/components/ProTable/interface";
import ClassroomPicker from "../components/ClassroomPicker.vue";
import type { RosterStudent } from "@manager/admin-module/rpc/manager/admin/v1/classroom_student";
import type { ClassroomGuardian } from "@manager/admin-module/rpc/manager/admin/v1/classroom_guardian";
import { useClassroom, loadEnrolled } from "../shared";

defineOptions({ name: "ClassroomGuardians", inheritAttrs: false });
const { BUTTONS } = useAuthButtons();
const { room, rooms, roomId, ready, manager, campusScope, campuses } = useClassroom();
const router = useRouter(),
  route = useRoute();
const students = ref<RosterStudent[]>([]);
const studentId = ref("");
const current = computed(() => students.value.find(item => item.id === studentId.value));
const table = ref<ProTableInstance>();
const loading = ref(false);
const visible = ref(false);
const saving = ref(false);
const form = reactive({ id: "", nickname: "", reason: "" });
const fields = computed<ProFormField[]>(() => [
  {
    prop: "reason",
    label: t("manager.classroom.revokeHint", { name: form.nickname }),
    component: "textarea",
    props: { maxlength: 255, rows: 3, showWordLimit: true },
    rules: [{ required: true, whitespace: true, max: 255, message: t("manager.classroom.required") }]
  }
]);
const headerActions = computed<HeaderActionProps[]>(() => [
  {
    label: t("manager.classroom.guardianInvite"),
    type: "primary",
    icon: Plus,
    onClick: () => {
      void router.push({ name: "ClassroomInvite", query: { classroom_id: roomId.value } });
    }
  }
]);
const columns = computed<ColumnProps[]>(() => [
  { prop: "roster_no", label: t("manager.classroom.rosterNo"), minWidth: 110, render: () => current.value?.roster_no ?? "" },
  { prop: "display_name", label: t("manager.classroom.student"), minWidth: 125, render: () => current.value?.display_name ?? "" },
  { prop: "nickname", label: t("manager.classroom.parent"), minWidth: 120 },
  { prop: "granted_at", label: t("manager.classroom.granted"), cellType: "datetime", minWidth: 175 },
  {
    prop: "active",
    label: t("common.field.status"),
    tag: true,
    enum: [
      { label: t("manager.classroom.linked"), value: true, tagType: "success" },
      { label: t("manager.classroom.revoked"), value: false, tagType: "info" }
    ],
    minWidth: 110
  },
  { prop: "revoke_reason", label: t("manager.classroom.reason"), minWidth: 135 },
  {
    prop: "operation",
    label: t("common.field.operation"),
    minWidth: 145,
    cellType: "actions",
    actions: [
      {
        label: t("manager.classroom.revoke"),
        type: "danger",
        link: true,
        icon: Delete,
        hidden: ({ row }) => !BUTTONS.value.revokeClassroomGuardian || !row.active,
        onClick: ({ row }) => open(row as ClassroomGuardian)
      }
    ]
  }
]);

watch(studentId, () => {
  visible.value = false;
});
watch(roomId, async id => {
  students.value = [];
  studentId.value = "";
  if (!id || !manager.value) return;
  loading.value = true;
  try {
    const rows = await loadEnrolled(id);
    if (roomId.value !== id) return;
    students.value = rows;
    studentId.value = rows.find(x => x.id === route.query.roster_id)?.id ?? rows.find(x => x.linked)?.id ?? rows[0]?.id ?? "";
  } finally {
    if (roomId.value === id) loading.value = false;
  }
});

/** 只读取当前选中学生的家校授权。 */
async function requestGuardianTable() {
  const result = await defClassroomGuardianService.ListClassroomGuardians({ id: studentId.value });
  return { data: result.items };
}

/** 每次打开只绑定所选家长的授权记录。 */
function open(grant: ClassroomGuardian) {
  Object.assign(form, { id: grant.id, nickname: grant.nickname, reason: "" });
  visible.value = true;
}

/** 保留解除理由及历史记录，不影响同一学生的其他家长。 */
async function revoke() {
  if (saving.value) return;
  saving.value = true;
  try {
    await defClassroomGuardianService.RevokeClassroomGuardian({ id: form.id, reason: form.reason });
    visible.value = false;
    ElMessage.success(t("manager.classroom.saved"));
    await table.value?.getTableList();
  } finally {
    saving.value = false;
  }
}
</script>
