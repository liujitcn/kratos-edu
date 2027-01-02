<template>
  <div class="table-box">
    <ClassroomPicker v-model="roomId" v-model:campus-scope="campusScope" :campuses="campuses" :rooms="rooms" />
    <ProTable
      v-if="ready"
      ref="table"
      :key="roomId + String(offline)"
      :columns="columns"
      :header-actions="headerActions"
      row-key="id"
      :request-api="room ? requestRosterTable : undefined"
    />
    <FormDialog
      ref="dialog"
      v-model="visible"
      width="520px"
      label-width="auto"
      :model="form"
      :title="form.id ? t('manager.classroom.editStudent') : t('manager.classroom.addStudent')"
      :fields="fields"
      :confirm-loading="saving"
      @confirm="save"
      @close="close"
    />
  </div>
</template>
<script setup lang="ts">
import { defClassroomStudentService } from "@manager/admin-module/api/manager/admin/v1/classroom_student";
import { computed, ref } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import { useAuthButtons } from "@liujitcn/kratos-admin-core/auth";
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import type { ColumnProps, HeaderActionProps, ProTableInstance } from "@liujitcn/kratos-admin-core/components/ProTable/interface";
import { buildPageRequest } from "@liujitcn/kratos-admin-core/table";
import FormDialog from "@liujitcn/kratos-admin-core/components/Dialog/FormDialog.vue";
import type { ProFormField } from "@liujitcn/kratos-admin-core/components/ProForm/interface";
import ClassroomPicker from "../components/ClassroomPicker.vue";
import { reactive, watch } from "vue";
import type { PageRosterRequest, RosterStudent } from "@manager/admin-module/rpc/manager/admin/v1/classroom_student";
import { useClassroom, confirmed } from "../shared";

defineOptions({ name: "ClassroomRoster", inheritAttrs: false });
const { BUTTONS } = useAuthButtons();
const { room, rooms, roomId, ready, manager, campusScope, campuses } = useClassroom();
const router = useRouter();
const offline = ref(false),
  visible = ref(false),
  saving = ref(false);
const table = ref<ProTableInstance>();
const dialog = ref<InstanceType<typeof FormDialog>>();
const defaults = { id: "", roster_no: "", display_name: "", revision: 0 };
const form = reactive({ ...defaults });
const fields = computed<ProFormField[]>(() =>
  ["roster_no", "display_name"].map(prop => ({
    prop,
    label: prop === "roster_no" ? t("manager.classroom.rosterNo") : t("manager.classroom.student"),
    component: "input",
    props: { maxlength: 64 },
    rules: [{ required: true, whitespace: true, message: t("manager.classroom.required") }]
  }))
);
const headerActions = computed<HeaderActionProps[]>(() => [
  {
    label: t("manager.classroom.addStudent"),
    type: "primary",
    icon: Plus,
    hidden: () => !manager.value || !BUTTONS.value.addRosterStudent,
    onClick: () => open()
  },
  {
    label: t("manager.classroom.import"),
    icon: Document,
    hidden: () => !manager.value,
    onClick: () => go("ClassroomRosterImport")
  },
  {
    label: t("manager.classroom.guardianInvite"),
    icon: UserFilled,
    hidden: () => !manager.value,
    onClick: () => go("ClassroomInvite")
  },
  {
    label: offline.value ? t("manager.classroom.showAll") : t("manager.classroom.offlineList"),
    icon: Tickets,
    onClick: () => {
      offline.value = !offline.value;
    }
  }
]);
const columns = computed<ColumnProps[]>(() => [
  { prop: "roster_no", label: t("manager.classroom.rosterNo"), minWidth: 115, search: { el: "input" } },
  { prop: "display_name", label: t("manager.classroom.student"), minWidth: 120, search: { el: "input" } },
  { prop: "classroom_id", label: t("manager.classroom.room"), minWidth: 125, render: () => room.value?.name ?? "" },
  {
    prop: "status",
    label: t("manager.classroom.enrollment"),
    minWidth: 110,
    tag: true,
    enum: [
      { value: 1, label: t("manager.classroom.enrolled"), tagType: "success" },
      { value: 2, label: t("manager.classroom.transferred"), tagType: "info" }
    ],
    search: offline.value ? undefined : { el: "select" }
  },
  {
    prop: "linked",
    label: t("manager.classroom.links"),
    minWidth: 110,
    tag: true,
    enum: [
      { value: true, label: t("manager.classroom.linked"), tagType: "success" },
      { value: false, label: t("manager.classroom.unlinked"), tagType: "warning" }
    ],
    search: offline.value ? undefined : { el: "select" }
  },
  {
    prop: "offline_notice",
    label: t("manager.classroom.notification"),
    minWidth: 115,
    render: ({ row }) =>
      row.status !== 1 ? "—" : row.offline_notice ? t("manager.classroom.offline") : t("manager.classroom.online")
  },
  {
    prop: "operation",
    label: t("common.field.operation"),
    minWidth: 325,
    cellType: "actions",
    actions: [
      {
        label: t("common.action.edit"),
        icon: EditPen,
        link: true,
        type: "primary",
        hidden: ({ row }) => !manager.value || row.status !== 1 || !BUTTONS.value.updateRosterStudent,
        onClick: ({ row }) => open(row as RosterStudent)
      },
      {
        label: t("manager.classroom.report"),
        icon: DataAnalysis,
        link: true,
        type: "primary",
        onClick: ({ row }) => go("ReportLearner", row.id)
      },
      {
        label: t("manager.classroom.links"),
        icon: User,
        link: true,
        type: "primary",
        hidden: ({ row }) => !manager.value || row.status !== 1,
        onClick: ({ row }) => go("ClassroomGuardians", row.id)
      },
      {
        label: t("manager.classroom.transfer"),
        icon: SwitchButton,
        link: true,
        type: "danger",
        hidden: ({ row }) => !manager.value || row.status !== 1 || !BUTTONS.value.transferOut,
        onClick: ({ row }) => transfer(row as RosterStudent)
      }
    ]
  }
]);
watch(roomId, () => {
  offline.value = false;
  close();
});

/** 按当前班级和在读、关联条件读取花名册，线下名单只显示未关联的在读行。 */
async function requestRosterTable(params: PageRosterRequest) {
  const data = await defClassroomStudentService.PageRoster(
    buildPageRequest({
      ...params,
      id: roomId.value,
      roster_no: params.roster_no ?? "",
      display_name: params.display_name ?? "",
      ...(offline.value ? { linked: false, status: 1 as const } : {})
    })
  );
  return { data: { list: data.items, total: Number(data.total) } };
}

/** 将当前班级和可选的学生编号传给同一操作入口。 */
function go(name: string, id?: string) {
  void router.push({ name, query: { classroom_id: roomId.value, roster_id: id } });
}

/** 班内编号是独立字段，同名学生使用不同记录。 */
function open(student?: RosterStudent) {
  close();
  if (student)
    Object.assign(form, {
      id: student.id,
      roster_no: student.roster_no,
      display_name: student.display_name,
      revision: student.revision
    });
  visible.value = true;
}

/** 清理学生表单和校验。 */
function close() {
  visible.value = false;
  Object.assign(form, defaults);
  dialog.value?.clearValidate();
}

/** 保存当前班级学生资料。 */
async function save() {
  if (saving.value) return;
  saving.value = true;
  try {
    if (form.id) await defClassroomStudentService.UpdateRosterStudent({ ...form });
    else
      await defClassroomStudentService.AddRosterStudent({
        id: roomId.value,
        display_name: form.display_name,
        roster_no: form.roster_no
      });
    close();
    ElMessage.success(t("manager.classroom.saved"));
    await table.value?.getTableList();
  } finally {
    saving.value = false;
  }
}

/** 转出前明确本次影响的家长授权数量。 */
async function transfer(student: RosterStudent) {
  if (
    !(await confirmed(
      t("manager.classroom.transferConfirm", {
        no: student.roster_no,
        name: student.display_name,
        count: student.guardian_count
      }),
      t("manager.classroom.transfer")
    ))
  )
    return;
  await defClassroomStudentService.TransferOut({ id: student.id, revision: student.revision });
  ElMessage.success(t("manager.classroom.saved"));
  await table.value?.getTableList();
}
</script>
