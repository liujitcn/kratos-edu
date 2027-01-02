<template>
  <div class="table-box">
    <ProTable
      ref="proTable"
      :key="kind"
      row-key="id"
      :search-col="{ xs: 1, sm: 2, md: 3, lg: 4, xl: 4 }"
      :columns="columns"
      :header-actions="headerActions"
      :request-api="requestCatalogTable"
    >
      <template #tableHeader>
        <el-segmented v-model="kind" class="catalog-kind" :options="kindOptions" @change="handleCloseDialog" />
      </template>
    </ProTable>

    <FormDialog
      ref="formDialogRef"
      v-model="dialog.visible"
      :title="dialogTitle"
      width="560px"
      label-width="auto"
      :model="formData"
      :fields="formFields"
      :form-props="{ disabled: dialog.readonly || saving }"
      :confirm-loading="saving"
      :close-on-click-modal="!saving"
      :close-on-press-escape="!saving"
      @confirm="handleSubmit"
      @close="handleCloseDialog"
    >
      <template v-if="dialog.readonly" #footer>
        <el-button @click="handleCloseDialog">{{ t("common.action.close") }}</el-button>
      </template>
    </FormDialog>
  </div>
</template>

<script setup lang="ts">
import { defSubjectGradeService } from "@manager/admin-module/api/manager/admin/v1/subject_grade";
import { defSubjectInfoService } from "@manager/admin-module/api/manager/admin/v1/subject_info";
import { computed, reactive, ref } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import { useAuthButtons } from "@liujitcn/kratos-admin-core/auth";
import FormDialog from "@liujitcn/kratos-admin-core/components/Dialog/FormDialog.vue";
import type { ProFormField } from "@liujitcn/kratos-admin-core/components/ProForm/interface";
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import type { ColumnProps, HeaderActionProps, ProTableInstance } from "@liujitcn/kratos-admin-core/components/ProTable/interface";
import { buildPageRequest } from "@liujitcn/kratos-admin-core/table";
import type { SaveGradeRequest } from "@manager/admin-module/rpc/manager/admin/v1/subject_grade";
import type { SaveSubjectInfoRequest } from "@manager/admin-module/rpc/manager/admin/v1/subject_info";

defineOptions({ name: "SubjectCatalog", inheritAttrs: false });

/** 教学目录中彼此独立的两类记录。 */
type CatalogKind = "subject" | "grade";

/** 目录查询和本地分页条件。 */
interface CatalogSearch {
  keyword?: string;
  enabled?: boolean;
  page_num?: number;
  page_size?: number;
}

/** 两类表单共用编码输入框，提交年级时映射为 grade_code。 */
type CatalogForm = SaveSubjectInfoRequest & Pick<SaveGradeRequest, "stage_code">;

const { BUTTONS } = useAuthButtons();
const proTable = ref<ProTableInstance>();
const formDialogRef = ref<InstanceType<typeof FormDialog>>();
const kind = ref<CatalogKind>("subject");
const isGrade = computed(() => kind.value === "grade");
const canSave = computed(() => BUTTONS.value[isGrade.value ? "subject:catalog:grade" : "subject:catalog:subject"]);
const kindOptions = computed(() => [
  { label: t("manager.catalog.subject"), value: "subject" },
  { label: t("manager.catalog.grade"), value: "grade" }
]);
const resource = computed(() => (isGrade.value ? t("manager.catalog.grade") : t("manager.catalog.subject")));
const nameLabel = computed(() => (isGrade.value ? t("manager.catalog.grade_name") : t("manager.catalog.subject_name")));
const codeLabel = computed(() => (isGrade.value ? t("manager.catalog.grade_code") : t("manager.catalog.subject_code")));
const statusOptions = computed(() => [
  { label: t("common.status.enabled"), value: true, tag_type: "success" },
  { label: t("common.status.disabled"), value: false, tag_type: "info" }
]);
const dialog = reactive({ visible: false, readonly: false });
const saving = ref(false);
const emptyForm: CatalogForm = { id: undefined, name: "", code: "", stage_code: "", sort_no: 1, enabled: true };
const formData = reactive<CatalogForm>({ ...emptyForm });
const dialogTitle = computed(() => {
  if (dialog.readonly) return t("manager.catalog.detail", { resource: resource.value });
  return t(formData.id ? "common.action.edit_resource" : "common.action.create_resource", { resource: resource.value });
});

/** 切换目录后按对应字段及维护权限显示列。 */
const columns = computed<ColumnProps[]>(() => [
  {
    prop: "name",
    label: nameLabel.value,
    align: "center",
    minWidth: 160,
    search: {
      el: "input",
      key: "keyword",
      label: t("manager.catalog.keyword"),
      props: { placeholder: t("manager.catalog.search") }
    }
  },
  ...(isGrade.value
    ? [{ prop: "stage_code", label: t("manager.catalog.stage_code"), minWidth: 110, align: "center" as const }]
    : []),
  { prop: isGrade.value ? "grade_code" : "code", label: codeLabel.value, minWidth: 120, align: "center" },
  { prop: "sort_no", label: t("common.field.sort"), minWidth: 80, align: "center" },
  { prop: "updated_at", label: t("common.field.updated_at"), cellType: "datetime", minWidth: 180, align: "center" },
  {
    prop: "enabled",
    label: t("common.field.status"),
    minWidth: 100,
    align: "center",
    tag: true,
    enum: statusOptions.value,
    search: { el: "select" }
  },
  {
    prop: "operation",
    label: t("common.field.operation"),
    cellType: "actions",
    actions: [
      {
        label: t("common.action.edit"),
        icon: EditPen,
        type: "primary",
        link: true,
        hidden: () => !canSave.value,
        onClick: scope => handleOpenDialog(scope.row.id)
      },
      {
        label: t("common.action.detail"),
        icon: View,
        type: "primary",
        link: true,
        onClick: scope => handleOpenDialog(scope.row.id, true)
      }
    ]
  }
]);

/** 工具栏只允许维护当前类别的老师新增记录。 */
const headerActions = computed<HeaderActionProps[]>(() => [
  {
    label: t("common.action.create_resource", { resource: resource.value }),
    type: "primary",
    icon: Plus,
    hidden: () => !canSave.value,
    onClick: () => handleOpenDialog()
  }
]);

/** 按契约长度生成目录文本字段及非空校验。 */
function textField(prop: keyof CatalogForm, label: string, max: number): ProFormField {
  return {
    prop,
    label,
    component: "input",
    props: { maxlength: max, placeholder: t("common.validation.required_input", { field: label }) },
    rules: [
      { required: true, whitespace: true, message: t("common.validation.required_input", { field: label }), trigger: "blur" },
      { max, message: t("common.validation.max_length", { field: label, max }), trigger: "blur" }
    ]
  };
}

/** 学段编码仅在年级表单中展示和校验。 */
const formFields = computed<ProFormField[]>(() => [
  textField("name", nameLabel.value, 64),
  ...(isGrade.value ? [textField("stage_code", t("manager.catalog.stage_code"), 32)] : []),
  textField("code", codeLabel.value, 32),
  {
    prop: "sort_no",
    label: t("common.field.sort"),
    component: "input-number",
    props: { min: 0, max: 2147483647, precision: 0, controlsPosition: "right", style: { width: "100%" } },
    rules: [{ required: true, type: "number", min: 0, message: t("manager.catalog.sort_required"), trigger: "blur" }]
  },
  { prop: "enabled", label: t("common.field.status"), component: "radio-group", options: statusOptions.value }
]);

/** 教学目录按租户整批返回，先按名称、编码和状态筛选，再按表格页码切片。 */
async function requestCatalogTable(params: CatalogSearch) {
  const { page_num, page_size, keyword, enabled } = buildPageRequest(params);
  const grade = isGrade.value;
  const catalog = await defSubjectInfoService.GetTeachingCatalog({});
  const rows = (grade ? catalog.grades : catalog.subjects) ?? [];
  const search = keyword?.toLowerCase();
  const filtered = rows.filter(row => {
    if (typeof enabled === "boolean" && row.enabled !== enabled) return false;
    if (!search) return true;
    const codes = "grade_code" in row ? [row.stage_code, row.grade_code] : [row.code];
    return [row.name, ...codes].some(value => value.toLowerCase().includes(search));
  });
  const start = (page_num - 1) * page_size;
  return { data: { list: filtered.slice(start, start + page_size), total: filtered.length } };
}

/** 详情和编辑均按当前目录重新读取，已失效的记录不允许转为新增。 */
async function handleOpenDialog(id?: string, readonly = false) {
  const grade = isGrade.value;
  await formDialogRef.value?.open({
    load: async () => {
      if (!id) return emptyForm;
      const result = await defSubjectInfoService.GetTeachingCatalog(grade ? { grade_id: id } : { subject_id: id });
      const row = (grade ? result.grades : result.subjects)?.find(item => item.id === id);
      if (!row) return;
      return {
        id,
        name: row.name,
        sort_no: row.sort_no,
        enabled: row.enabled,
        code: "grade_code" in row ? row.grade_code : row.code,
        stage_code: "stage_code" in row ? row.stage_code : ""
      };
    },
    commit: data => {
      if (!data) {
        formDialogRef.value?.close();
        ElMessage.warning(t("manager.catalog.missing"));
        proTable.value?.getTableList();
        return;
      }
      dialog.readonly = readonly;
      Object.assign(formData, data);
    }
  });
}

/** 关闭弹窗，清除前一次编辑值和字段校验。 */
function handleCloseDialog() {
  formDialogRef.value?.close();
  formDialogRef.value?.resetFields();
  formDialogRef.value?.clearValidate();
  Object.assign(formData, emptyForm);
}

/** 只提交当前类别可编辑的字段，保存成功后重新查询。 */
async function handleSubmit() {
  if (saving.value || dialog.readonly || !canSave.value) return;
  saving.value = true;
  try {
    const { id, name, code, stage_code, sort_no, enabled } = formData;
    if (isGrade.value) {
      await defSubjectGradeService.SaveGrade({ id, name, stage_code, grade_code: code, sort_no, enabled });
    } else {
      await defSubjectInfoService.SaveSubjectInfo({ id, name, code, sort_no, enabled });
    }
    ElMessage.success(t("common.message.save_success"));
    handleCloseDialog();
    proTable.value?.getTableList();
  } finally {
    saving.value = false;
  }
}
</script>

<style scoped lang="scss">
.catalog-kind {
  margin-right: 12px;
}
</style>
