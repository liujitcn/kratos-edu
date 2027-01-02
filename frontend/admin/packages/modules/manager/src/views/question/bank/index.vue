<template>
  <div class="table-box">
    <ProTable ref="table" row-key="id" :columns="columns" :header-actions="actions" :request-api="requestBankTable" />
    <FormDialog
      ref="dialog"
      v-model="visible"
      :title="t('manager.question.bank')"
      width="540px"
      :model="form"
      :fields="fields"
      :confirm-loading="saving"
      @confirm="save"
      @close="close"
    />
  </div>
</template>
<script setup lang="ts">
import { defQuestionBankService } from "@manager/admin-module/api/manager/admin/v1/question_bank";
import { computed, ref, reactive } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import { useAuthButtons } from "@liujitcn/kratos-admin-core/auth";
import { useUserStore } from "@liujitcn/kratos-admin-core/stores/runtime";
import FormDialog from "@liujitcn/kratos-admin-core/components/Dialog/FormDialog.vue";
import type { ProFormField } from "@liujitcn/kratos-admin-core/components/ProForm/interface";
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import type { ColumnProps, HeaderActionProps, ProTableInstance } from "@liujitcn/kratos-admin-core/components/ProTable/interface";
import { buildPageRequest } from "@liujitcn/kratos-admin-core/table";
import {
  SaveQuestionBankRequest,
  type PageQuestionBanksRequest,
  type QuestionBank
} from "@manager/admin-module/rpc/manager/admin/v1/question_bank";
import { useQuestionCatalog } from "../shared";
defineOptions({ name: "QuestionBank", inheritAttrs: false });
const { BUTTONS } = useAuthButtons();
const userStore = useUserStore();
const { subjects, reload } = useQuestionCatalog(false);
const router = useRouter();
const table = ref<ProTableInstance>();
const dialog = ref<InstanceType<typeof FormDialog>>();
const visible = ref(false),
  saving = ref(false);
const emptyForm = { ...SaveQuestionBankRequest.fromJSON({ status: 1, visibility: 1 }), subject_id: "" };
const form = reactive({ ...emptyForm });
const subjectOptions = computed(() => subjects.value.map(x => ({ label: x.name, value: x.id })));
const visibility = computed(() => [
  { value: 1, label: t("manager.question.private") },
  { value: 2, label: t("manager.question.shared") }
]);
// 教师可查询共享题库，只有目录和题库管理员可维护共享内容。
const writableVisibility = computed(() =>
  ["catalog_manager", "question_manager"].includes(userStore.userInfo.role_code) ? visibility.value : visibility.value.filter(item => item.value === 1)
);
const statuses = computed(() => [
  { value: 1, label: t("common.status.enabled"), tag_type: "success" },
  { value: 2, label: t("common.status.disabled"), tag_type: "info" }
]);
const fields = computed<ProFormField[]>(() => [
  {
    prop: "name",
    label: t("manager.question.name"),
    component: "input",
    props: { maxlength: 64 },
    rules: [{ required: true, whitespace: true, message: t("manager.question.required") }]
  },
  {
    prop: "subject_id",
    label: t("manager.catalog.subject"),
    component: "select",
    options: subjectOptions.value,
    props: { disabled: !!form.id, placeholder: t("common.placeholder.select") },
    rules: [{ required: true, message: t("manager.question.required") }]
  },
  { prop: "visibility", label: t("manager.question.visibility"), component: "radio-group", options: writableVisibility.value },
  { prop: "status", label: t("common.field.status"), component: "radio-group", options: statuses.value }
]);
const columns = computed<ColumnProps[]>(() => [
  { prop: "name", label: t("manager.question.name"), minWidth: 160, search: { el: "input", key: "keyword" } },
  { prop: "subject_id", label: t("manager.catalog.subject"), enum: subjectOptions.value, search: { el: "select" } },
  { prop: "visibility", label: t("manager.question.visibility"), enum: visibility.value, tag: true, search: { el: "select" } },
  { prop: "status", label: t("common.field.status"), enum: statuses.value, tag: true, search: { el: "select" } },
  {
    prop: "operation",
    label: t("common.field.operation"),
    cellType: "actions",
    actions: [
      {
        label: t("manager.question.items"),
        icon: List,
        type: "primary",
        link: true,
        onClick: ({ row }) => {
          void router.push({ name: "QuestionItem", query: { bank_id: row.id } });
        }
      },
      {
        label: t("common.action.edit"),
        icon: EditPen,
        type: "primary",
        link: true,
        hidden: ({ row }) => !row.writable || !BUTTONS.value.saveQuestionBank,
        onClick: ({ row }) => open(row as QuestionBank)
      }
    ]
  }
]);
const actions = computed<HeaderActionProps[]>(() => [
  {
    label: t("manager.question.createBank"),
    type: "primary",
    icon: Plus,
    hidden: () => !BUTTONS.value.saveQuestionBank,
    onClick: () => open()
  }
]);
/** 查询授权范围内的共享及个人题库。 */
async function requestBankTable(params: PageQuestionBanksRequest) {
  const data = await defQuestionBankService.PageQuestionBanks({ ...buildPageRequest(params), keyword: params.keyword || "" });
  return { data: { list: data.items, total: data.total } };
}
/** 编辑保留版本号，新增默认仅本人可见。 */
async function open(row?: QuestionBank) {
  await reload();
  Object.assign(form, row ? SaveQuestionBankRequest.fromJSON(row) : emptyForm);
  visible.value = true;
}
/** 清理对话框的校验状态。 */
function close() {
  visible.value = false;
  dialog.value?.resetFields();
  dialog.value?.clearValidate();
}
/** 提交题库及当前修订号。 */
async function save() {
  if (saving.value) return;
  saving.value = true;
  try {
    await defQuestionBankService.SaveQuestionBank(form);
    ElMessage.success(t("common.message.save_success"));
    close();
    table.value?.getTableList();
  } finally {
    saving.value = false;
  }
}
</script>
