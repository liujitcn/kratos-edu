<template>
  <div class="table-box">
    <ProTable ref="table" :columns="columns" row-key="id" :header-actions="headerActions" :request-api="requestClassroomTable">
      <template #name="{ row }">
        <el-button v-if="row.status === 1" link type="primary" @click="go('ReportClass', row.id)">{{ row.name }}</el-button>
        <span v-else>{{ row.name }}</span>
      </template>
      <template #role="{ row }">
        <el-space wrap>
          <el-tag :type="row.role === 1 ? 'primary' : 'info'">{{
            row.role === 1 ? t("manager.classroom.owner") : t("manager.classroom.teacher")
          }}</el-tag>
          <el-tag v-if="row.is_head_teacher" type="success">{{ t("manager.classroom.head") }}</el-tag>
        </el-space>
      </template>
    </ProTable>
    <FormDialog
      ref="dialog"
      v-model="visible"
      :title="title"
      width="560px"
      label-width="auto"
      :model="form"
      :fields="fields"
      :confirm-loading="saving"
      :close-on-click-modal="false"
      @confirm="save"
      @close="close"
    />
    <FormDialog
      v-model="dissolveVisible"
      :title="t('manager.classroom.dissolve')"
      :confirm-text="t('manager.classroom.dissolve')"
      :confirm-loading="saving"
      :model="confirmation"
      :fields="dissolveFields"
      :form-props="{ disabled: saving }"
      label-position="top"
      destroy-on-close
      :close-on-click-modal="false"
      @submit.prevent
      @confirm="dissolve"
      @closed="target = undefined"
    />
  </div>
</template>
<script setup lang="ts">
import { defClassroomInfoService } from "@manager/admin-module/api/manager/admin/v1/classroom_info";
import { defClassroomMemberService } from "@manager/admin-module/api/manager/admin/v1/classroom_member";
import { computed, h, reactive, ref } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import { useAuthButtons } from "@liujitcn/kratos-admin-core/auth";
import { useUserStore } from "@liujitcn/kratos-admin-core/stores/runtime";
import { useTenantScope } from "@liujitcn/kratos-admin-core/tenant";
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import type { ColumnProps, HeaderActionProps, ProTableInstance } from "@liujitcn/kratos-admin-core/components/ProTable/interface";
import { buildPageRequest } from "@liujitcn/kratos-admin-core/table";
import FormDialog from "@liujitcn/kratos-admin-core/components/Dialog/FormDialog.vue";
import type { ProFormField } from "@liujitcn/kratos-admin-core/components/ProForm/interface";
import type {
  ClassroomCampus,
  ClassroomInfo,
  ClassroomTeacher,
  PageClassroomInfoRequest
} from "@manager/admin-module/rpc/manager/admin/v1/classroom_info";
import ClassroomCampusSelect from "../components/ClassroomCampusSelect.vue";
import { classroomCampusId, confirmed, useClassroomCatalog } from "../shared";

defineOptions({ name: "ClassroomList", inheritAttrs: false });
const { BUTTONS } = useAuthButtons();
const userStore = useUserStore();
const { isDefaultTenant } = useTenantScope();
const { subjects, grades, subjectText } = useClassroomCatalog();
const router = useRouter();
const table = ref<ProTableInstance>();
const dialog = ref<InstanceType<typeof FormDialog>>();
const visible = ref(false),
  saving = ref(false),
  assign = ref(false);
const teachers = ref<ClassroomTeacher[]>([]);
const campuses = ref<ClassroomCampus[]>([]);
const campusOptions = computed(() => campuses.value.map(campus => ({ value: campus.id, label: campus.name })));
const dissolveVisible = ref(false);
const target = ref<ClassroomInfo>();
const confirmation = reactive({ name: "" });
const dissolveFields = computed<ProFormField[]>(() => {
  const row = target.value;
  if (!row) return [];
  return [
    {
      prop: "name",
      label: t("manager.classroom.dissolveConfirm", { name: row.name, students: row.student_count, linked: row.linked_count }),
      component: "input",
      props: { maxlength: 128, modelModifiers: { trim: false } },
      rules: [{ required: true, type: "enum", enum: [row.name], message: t("manager.classroom.mismatch") }]
    }
  ];
});
const defaults = {
  id: "",
  name: "",
  grade_id: "",
  project_id: "",
  revision: 0,
  head_teacher_id: "0",
  is_head_teacher: false,
  subject_ids: [] as string[]
};
const form = reactive({ ...defaults });
const title = computed(() =>
  assign.value ? t("manager.classroom.setHead") : form.id ? t("manager.classroom.edit") : t("manager.classroom.new")
);
const required = { required: true, message: t("manager.classroom.required") };
const fields = computed<ProFormField[]>(() =>
  assign.value
    ? [
        {
          prop: "head_teacher_id",
          label: t("manager.classroom.head"),
          component: "select",
          options: [
            { label: t("manager.classroom.noHead"), value: "0" },
            ...teachers.value.map(x => ({ label: x.nickname + " · " + subjectText(x.subject_ids), value: x.member_id }))
          ]
        }
      ]
    : [
        {
          prop: "name",
          label: t("manager.classroom.name"),
          component: "input",
          props: { maxlength: 128 },
          rules: [{ ...required, whitespace: true }]
        },
        { prop: "grade_id", label: t("manager.catalog.grade"), component: "select", options: grades.value, rules: [required] },
        {
          prop: "project_id",
          label: t("manager.classroom.campus"),
          component: "select",
          props: { placeholder: campuses.value.some(campus => campus.enabled) ? undefined : t("manager.classroom.noCampus") },
          options: campuses.value.filter(campus => campus.enabled || campus.id === form.project_id)
            .map(campus => ({ value: campus.id, label: campus.name })),
          rules: form.id ? [] : [required]
        },
        {
          prop: "subject_ids",
          label: t("manager.classroom.subjects"),
          component: "select",
          props: { multiple: true },
          options: subjects.value,
          visible: () => !form.id,
          rules: [{ ...required, type: "array", min: 1 }]
        },
        {
          prop: "is_head_teacher",
          label: t("manager.classroom.head"),
          component: "checkbox",
          checkboxLabel: t("manager.classroom.isHead"),
          visible: () => !form.id
        }
      ]
);
const headerActions = computed<HeaderActionProps[]>(() => [
  {
    label: t("manager.classroom.new"),
    type: "primary",
    icon: Plus,
    hidden: () => userStore.userInfo.role_code !== "teacher" || !BUTTONS.value.createClassroomInfo,
    onClick: () => open()
  }
]);
const columns = computed<ColumnProps[]>(() => [
  { prop: "name", label: t("manager.classroom.name"), minWidth: 150, search: { el: "input", key: "keyword" } },
  {
    prop: "project_id",
    label: t("manager.classroom.campus"),
    search: {
      key: "tenant_project_tree_value",
      label: isDefaultTenant.value ? `${t("manager.classroom.school")} / ${t("manager.classroom.campus")}` : t("manager.classroom.campus"),
      render: ({ searchParam }) => h(ClassroomCampusSelect, {
        modelValue: searchParam.tenant_project_tree_value,
        campuses: campuses.value,
        "onUpdate:modelValue": value => { searchParam.tenant_project_tree_value = value; }
      })
    },
    minWidth: 115,
    render: ({ row }) => {
      const id = row.project_id;
      if (!id || id === "0") return t("manager.classroom.campusUnassigned");
      return campusOptions.value.find(campus => campus.value === id)?.label ?? t("manager.classroom.campusUnavailable");
    }
  },
  {
    prop: "grade_id",
    label: t("manager.catalog.grade"),
    enum: grades.value,
    search: { el: "select" },
    minWidth: 110,
    render: ({ row }) => row.grade_name
  },
  {
    prop: "role",
    label: t("manager.classroom.myRole"),
    minWidth: 175,
    enum: [
      { value: 1, label: t("manager.classroom.owner") },
      { value: 2, label: t("manager.classroom.collaborator") }
    ],
    search: { el: "select" }
  },
  {
    prop: "subject_ids",
    label: t("manager.classroom.subjects"),
    minWidth: 120,
    render: ({ row }) => subjectText(row.subject_ids),
    enum: subjects.value,
    search: { el: "select", key: "subject_id" }
  },
  {
    prop: "head_teacher_name",
    label: t("manager.classroom.head"),
    minWidth: 115,
    render: ({ row }) => row.head_teacher_name || t("manager.classroom.noHead")
  },
  { prop: "student_count", label: t("manager.classroom.students"), minWidth: 100 },
  {
    prop: "status",
    label: t("common.field.status"),
    minWidth: 95,
    tag: true,
    enum: [
      { label: t("manager.classroom.active"), value: 1, tagType: "success" },
      { label: t("manager.classroom.archived"), value: 2, tagType: "info" }
    ],
    search: { el: "select" }
  },
  {
    prop: "operation",
    label: t("common.field.operation"),
    cellType: "actions",
    minWidth: 335,
    actions: [
      {
        label: t("manager.classroom.roster"),
        link: true,
        type: "primary",
        icon: Tickets,
        hidden: ({ row }) => row.status !== 1,
        onClick: ({ row }) => go("ClassroomRoster", row.id)
      },
      {
        label: t("manager.classroom.setHead"),
        link: true,
        type: "primary",
        icon: User,
        hidden: ({ row }) => row.role !== 1 || row.status !== 1 || !BUTTONS.value.updateClassroomInfo,
        onClick: ({ row }) => open(row as ClassroomInfo, true)
      },
      {
        label: t("common.action.edit"),
        link: true,
        type: "primary",
        icon: EditPen,
        hidden: ({ row }) => row.role !== 1 || row.status !== 1 || !BUTTONS.value.updateClassroomInfo,
        onClick: ({ row }) => open(row as ClassroomInfo)
      },
      {
        label: t("manager.classroom.dissolve"),
        link: true,
        type: "danger",
        icon: Delete,
        hidden: ({ row }) => row.role !== 1 || row.status !== 1 || !BUTTONS.value.dissolveClassroomInfo,
        onClick: ({ row }) => {
          target.value = row as ClassroomInfo;
          confirmation.name = "";
          dissolveVisible.value = true;
        }
      },
      {
        label: t("manager.classroom.leave"),
        link: true,
        type: "danger",
        icon: SwitchButton,
        hidden: ({ row }) => row.role === 1 || row.status !== 1 || !BUTTONS.value.leaveClassroomInfo,
        onClick: ({ row }) => leave(row as ClassroomInfo)
      }
    ]
  }
]);

/** 打开同一班级的花名册或学习报告。 */
function go(name: string, id: string) {
  void router.push({ name, query: { classroom_id: id } });
}

/** 由服务端按角色、校区、班名、年级与学科筛选，同时刷新校区选项。 */
async function requestClassroomTable({ tenant_project_tree_value, ...params }: PageClassroomInfoRequest & { tenant_project_tree_value?: string }) {
  const data = await defClassroomInfoService.PageClassroomInfo(buildPageRequest({
    ...params,
    keyword: params.keyword ?? "",
    project_id: classroomCampusId(tenant_project_tree_value),
    include_campuses: true
  }));
  campuses.value = data.campuses;
  return { data: { list: data.items, total: Number(data.total) } };
}

/** 新建时带入唯一启用校区，编辑时重读班级归属、版本和有效老师。 */
async function open(row?: ClassroomInfo, head = false) {
  close();
  assign.value = head;
  if (row) {
    const result = await defClassroomInfoService.GetClassroomInfo({ id: row.id });
    if (!result.classroom) return;
    const item = result.classroom;
    Object.assign(form, {
      id: item.id,
      name: item.name,
      grade_id: item.grade_id,
      project_id: item.project_id === "0" ? "" : item.project_id,
      revision: item.revision,
      head_teacher_id: item.head_teacher_id || "0"
    });
    teachers.value = result.teachers;
  } else {
    const enabled = campuses.value.filter(campus => campus.enabled);
    if (enabled.length === 1) form.project_id = enabled[0].id;
  }
  visible.value = true;
}

/** 清空对话框，包括旧班级的老师候选。 */
function close() {
  visible.value = false;
  dialog.value?.clearValidate();
  Object.assign(form, defaults, { subject_ids: [] });
  teachers.value = [];
}

/** 创建班级或仅提交编辑入口允许变更的字段。 */
async function save() {
  if (saving.value) return;
  saving.value = true;
  try {
    const { id, name, grade_id, revision, head_teacher_id, subject_ids, is_head_teacher, project_id } = form;
    if (id)
      await defClassroomInfoService.UpdateClassroomInfo({
        id,
        name,
        grade_id,
        project_id: assign.value ? undefined : project_id || undefined,
        revision,
        head_teacher_id: assign.value ? head_teacher_id : undefined
      });
    else await defClassroomInfoService.CreateClassroomInfo({ name, grade_id, subject_ids, is_head_teacher, project_id });
    close();
    ElMessage.success(t("manager.classroom.saved"));
    await table.value?.getTableList();
  } finally {
    saving.value = false;
  }
}

/** 仅按表单核对过的班名和原始版本提交解散。 */
async function dissolve() {
  const row = target.value;
  if (!row || saving.value || confirmation.name !== row.name) return;
  saving.value = true;
  try {
    await defClassroomInfoService.DissolveClassroomInfo({ id: row.id, revision: row.revision, name: confirmation.name });
    dissolveVisible.value = false;
    ElMessage.success(t("manager.classroom.saved"));
    await table.value?.getTableList();
  } finally {
    saving.value = false;
  }
}

/** 协作老师只能退出本人关系。 */
async function leave(row: ClassroomInfo) {
  if (!(await confirmed(t("manager.classroom.leaveConfirm", { name: row.name }), t("manager.classroom.leave")))) return;
  await defClassroomMemberService.LeaveClassroomInfo({ id: row.id });
  ElMessage.success(t("manager.classroom.saved"));
  await table.value?.getTableList();
}
</script>
