<template>
  <div class="table-box">
    <ClassroomPicker v-model="roomId" v-model:campus-scope="campusScope" :campuses="campuses" :rooms="rooms" />
    <ProTable
      v-if="ready"
      :key="roomId"
      ref="table"
      row-key="member_id"
      :pagination="false"
      :columns="columns"
      :header-actions="headerActions"
      :request-api="room ? requestTeacherTable : undefined"
    >
      <template #role="{ row }">
        <el-space wrap>
          <el-tag v-if="row.role === 1">{{ t("manager.classroom.owner") }}</el-tag>
          <el-tag :type="row.is_head_teacher ? 'success' : 'info'">{{
            row.is_head_teacher ? t("manager.classroom.head") : t("manager.classroom.teacher")
          }}</el-tag>
        </el-space>
      </template>
    </ProTable>
    <FormDialog
      ref="dialog"
      v-model="visible"
      :title="teacher ? t('manager.classroom.adjust') : t('manager.classroom.setHead')"
      width="540px"
      label-width="auto"
      :model="form"
      :fields="fields"
      :confirm-loading="saving"
      @confirm="save"
      @close="close"
    />
  </div>
</template>
<script setup lang="ts">
import { defClassroomInfoService } from "@manager/admin-module/api/manager/admin/v1/classroom_info";
import { defClassroomMemberService } from "@manager/admin-module/api/manager/admin/v1/classroom_member";
import { defClassroomTeacherSubjectService } from "@manager/admin-module/api/manager/admin/v1/classroom_teacher_subject";
import { computed, ref } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import { useAuthButtons } from "@liujitcn/kratos-admin-core/auth";
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import type { ColumnProps, HeaderActionProps, ProTableInstance } from "@liujitcn/kratos-admin-core/components/ProTable/interface";
import FormDialog from "@liujitcn/kratos-admin-core/components/Dialog/FormDialog.vue";
import type { ProFormField } from "@liujitcn/kratos-admin-core/components/ProForm/interface";
import ClassroomPicker from "../components/ClassroomPicker.vue";
import { reactive, watch } from "vue";
import type { ClassroomInfo, ClassroomTeacher } from "@manager/admin-module/rpc/manager/admin/v1/classroom_info";
import { useClassroom, confirmed, useClassroomCatalog } from "../shared";
defineOptions({ name: "ClassroomTeachers", inheritAttrs: false });
const { BUTTONS } = useAuthButtons();
const { room, rooms, roomId, ready, reload, campusScope, campuses } = useClassroom();
const { subjects, subjectText } = useClassroomCatalog();
const router = useRouter();
const table = ref<ProTableInstance>();
const dialog = ref<InstanceType<typeof FormDialog>>();
const teacher = ref<ClassroomTeacher>();
const members = ref<ClassroomTeacher[]>([]);
const detail = ref<ClassroomInfo>();
const visible = ref(false),
  saving = ref(false);
const form = reactive({ head_teacher_id: "0", subject_ids: [] as string[] });
const owner = computed(() => room.value?.role === 1);
const fields = computed<ProFormField[]>(() =>
  teacher.value
    ? [
        {
          prop: "subject_ids",
          label: t("manager.classroom.subjects"),
          component: "select",
          options: subjects.value,
          props: { multiple: true },
          rules: [{ type: "array", min: 1, required: true, message: t("manager.classroom.required") }]
        }
      ]
    : [
        {
          prop: "head_teacher_id",
          label: t("manager.classroom.head"),
          component: "select",
          options: [
            { label: t("manager.classroom.noHead"), value: "0" },
            ...members.value.map(x => ({ label: x.nickname + " · " + subjectText(x.subject_ids), value: x.member_id }))
          ]
        }
      ]
);
const headerActions = computed<HeaderActionProps[]>(() => [
  {
    label: t("manager.classroom.teacherInvite"),
    icon: Plus,
    type: "primary",
    hidden: () => !owner.value,
    onClick: () => {
      void router.push({ name: "ClassroomInvite", query: { classroom_id: roomId.value, purpose: "2" } });
    }
  },
  {
    label: t("manager.classroom.setHead"),
    icon: User,
    hidden: () => !owner.value || !BUTTONS.value.updateClassroomInfo,
    onClick: () => open()
  }
]);
const columns = computed<ColumnProps[]>(() => [
  {
    prop: "nickname",
    label: t("manager.classroom.teacher"),
    minWidth: 135,
    render: ({ row }) => row.nickname + (row.member_id === room.value?.member_id ? t("manager.classroom.me") : "")
  },
  { prop: "role", label: t("manager.classroom.myRole"), minWidth: 180 },
  {
    prop: "subject_ids",
    label: t("manager.classroom.subjects"),
    minWidth: 150,
    render: ({ row }) => subjectText(row.subject_ids)
  },
  { prop: "joined_at", label: t("manager.classroom.joined"), cellType: "datetime", minWidth: 175 },
  {
    prop: "operation",
    label: t("common.field.operation"),
    minWidth: 210,
    cellType: "actions",
    actions: [
      {
        label: t("manager.classroom.adjust"),
        icon: EditPen,
        type: "primary",
        link: true,
        hidden: () => !owner.value || !BUTTONS.value.setTeacherSubjects,
        onClick: ({ row }) => open(row.member_id)
      },
      {
        label: t("manager.classroom.remove"),
        icon: Delete,
        type: "danger",
        link: true,
        hidden: ({ row }) => !owner.value || row.role === 1 || !BUTTONS.value.removeTeacher,
        disabled: ({ row }) => row.is_head_teacher,
        onClick: ({ row }) => remove(row as ClassroomTeacher)
      }
    ]
  }
]);
watch(roomId, close);

/** 老师列表只来源于当前班级详情。 */
async function requestTeacherTable() {
  const result = await defClassroomInfoService.GetClassroomInfo({ id: roomId.value });
  return { data: result.teachers };
}

/** 重新查询当前授权与版本后打开任教或班主任设置。 */
async function open(id?: string) {
  const current = roomId.value;
  const result = await defClassroomInfoService.GetClassroomInfo({ id: current });
  if (current !== roomId.value || result.classroom?.role !== 1) return;
  detail.value = result.classroom;
  members.value = result.teachers;
  teacher.value = id ? result.teachers.find(x => x.member_id === id) : undefined;
  if (id && !teacher.value) return;
  form.subject_ids = [...(teacher.value?.subject_ids ?? [])];
  form.head_teacher_id = detail.value.head_teacher_id || "0";
  visible.value = true;
}

/** 关闭浮层时清空之前的老师列表和权限快照。 */
function close() {
  visible.value = false;
  teacher.value = undefined;
  members.value = [];
  detail.value = undefined;
  dialog.value?.clearValidate();
}

/** 任教学科与班主任职责独立修改。 */
async function save() {
  if (!detail.value || saving.value) return;
  const { id, name, grade_id, revision } = detail.value;
  saving.value = true;
  try {
    if (teacher.value)
      await defClassroomTeacherSubjectService.SetTeacherSubjects({
        id,
        member_id: teacher.value.member_id,
        subject_ids: form.subject_ids
      });
    else
      await defClassroomInfoService.UpdateClassroomInfo({ id, name, grade_id, revision, head_teacher_id: form.head_teacher_id });
    close();
    ElMessage.success(t("manager.classroom.saved"));
    await reload();
    await table.value?.getTableList();
  } finally {
    saving.value = false;
  }
}

/** 移除老师前确认影响，班主任须先移交或撤销。 */
async function remove(item: ClassroomTeacher) {
  const id = roomId.value;
  if (!(await confirmed(t("manager.classroom.removeConfirm", { name: item.nickname }), t("manager.classroom.remove")))) return;
  await defClassroomMemberService.RemoveTeacher({ id, member_id: item.member_id });
  ElMessage.success(t("manager.classroom.saved"));
  await table.value?.getTableList();
}
</script>
