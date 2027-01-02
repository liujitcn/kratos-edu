<template>
  <div class="table-box">
    <ProTable
      ref="table"
      row-key="id"
      :columns="columns"
      :header-actions="headerActions"
      :request-api="requestPointTable"
      :default-expand-all="true"
      :tree-props="{ children: 'children' }"
    />
    <FormDialog
      ref="dialog"
      v-model="visible"
      :title="title"
      width="660px"
      label-width="auto"
      :model="form"
      :fields="fields"
      :form-props="{ disabled: readonly || saving }"
      :confirm-loading="saving"
      :close-on-click-modal="!saving"
      :close-on-press-escape="!saving"
      @confirm="submit"
      @close="closeDialog"
    >
      <template #coverage>
        <el-table :data="coverage.get(form.id ?? '') ?? []" border max-height="250">
          <el-table-column prop="book" :label="t('manager.catalog.edition')" min-width="160" />
          <el-table-column prop="grade" :label="t('manager.catalog.grade')" min-width="100" />
          <el-table-column prop="chapter" :label="t('manager.catalog.chapter')" min-width="130" />
        </el-table>
      </template>
      <template v-if="readonly" #footer>
        <el-button @click="closeDialog">{{ t("common.action.close") }}</el-button>
      </template>
    </FormDialog>
  </div>
</template>

<script setup lang="ts">
import { defSubjectInfoService } from "@manager/admin-module/api/manager/admin/v1/subject_info";
import { defSubjectKnowledgePointService } from "@manager/admin-module/api/manager/admin/v1/subject_knowledge_point";
import { computed, reactive, ref, shallowRef } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import { useAuthButtons } from "@liujitcn/kratos-admin-core/auth";
import FormDialog from "@liujitcn/kratos-admin-core/components/Dialog/FormDialog.vue";
import type { ProFormField } from "@liujitcn/kratos-admin-core/components/ProForm/interface";
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import type { ColumnProps, HeaderActionProps, ProTableInstance } from "@liujitcn/kratos-admin-core/components/ProTable/interface";
import type { GetTeachingCatalogResponse } from "@manager/admin-module/rpc/manager/admin/v1/subject_info";
import type { SaveKnowledgePointRequest } from "@manager/admin-module/rpc/manager/admin/v1/subject_knowledge_point";
import { nodeFields, parentField, selectField, statusOptions, textbookLabel, textField, treeTable } from "../tree";
import type { TreeSearch } from "../tree";

defineOptions({ name: "SubjectPoint", inheritAttrs: false });

/** 一个知识点在不同教材中的覆盖记录。 */
interface Coverage {
  book: string;
  grade: string;
  chapter: string;
}

const { BUTTONS } = useAuthButtons();
const table = ref<ProTableInstance>();
const dialog = ref<InstanceType<typeof FormDialog>>();
const catalog = shallowRef<GetTeachingCatalogResponse>();
const visible = ref(false);
const readonly = ref(false);
const saving = ref(false);
const empty: SaveKnowledgePointRequest = {
  id: undefined,
  subject_id: "",
  parent_id: "0",
  code: "",
  name: "",
  sort_no: 1,
  enabled: true
};
const form = reactive({ ...empty });
const subjects = computed(() =>
  (catalog.value?.subjects ?? []).map(row => ({ label: row.name, value: row.id, disabled: !row.enabled }))
);
const title = computed(() => {
  const resource = t("manager.catalog.point");
  if (readonly.value) return t("manager.catalog.detail", { resource });
  return t(form.id ? "common.action.edit_resource" : "common.action.create_resource", { resource });
});

/** 按知识点 ID 反查章节，保留跨册、跨年级及历史版本。 */
const coverage = computed(() => {
  const result = new Map<string, Coverage[]>();
  if (!catalog.value) return result;
  const books = new Map(catalog.value.textbooks.map(item => [item.id, item]));
  const grades = new Map(catalog.value.grades.map(item => [item.id, item.name]));
  for (const row of catalog.value.chapters) {
    const book = books.get(row.textbook_id);
    if (!book) continue;
    const label = textbookLabel(book);
    const entry = {
      book: book.enabled ? label : label + " · " + t("common.status.disabled"),
      grade: grades.get(book.grade_id) ?? "—",
      chapter: row.enabled ? row.name : row.name + " · " + t("common.status.disabled")
    };
    for (const id of row.point_ids) {
      const links = result.get(id) ?? [];
      links.push(entry);
      result.set(id, links);
    }
  }
  return result;
});

/** 维护上级知识点时限制在原学科下，并排除当前分支。 */
const fields = computed<ProFormField[]>(() => [
  selectField("subject_id", t("manager.catalog.subject"), subjects.value, !!form.id, () => {
    form.parent_id = "0";
  }),
  parentField(
    (catalog.value?.points ?? []).filter(row => row.subject_id === form.subject_id),
    form.id,
    form.enabled
  ),
  textField("name", t("manager.catalog.point"), 128),
  textField("code", t("manager.catalog.point_code"), 64),
  ...nodeFields.value,
  { prop: "coverage", label: t("manager.catalog.coverage"), component: "slot", slotName: "coverage", visible: () => !!form.id }
]);

const headerActions = computed<HeaderActionProps[]>(() => [
  {
    label: t("common.action.create_resource", { resource: t("manager.catalog.point") }),
    type: "primary",
    icon: Plus,
    hidden: () => !BUTTONS.value.saveKnowledgePoint,
    onClick: () => openDialog()
  }
]);

/** 普通老师可查看详情与关联章节，有维护权限时显示编辑与子级新增。 */
const columns = computed<ColumnProps[]>(() => [
  {
    prop: "name",
    label: t("manager.catalog.point"),
    align: "left",
    minWidth: 175,
    search: { el: "input", key: "keyword", label: t("manager.catalog.keyword") }
  },
  { prop: "code", label: t("manager.catalog.point_code"), minWidth: 110 },
  { prop: "subject_id", label: t("manager.catalog.subject"), enum: subjects.value, minWidth: 100, search: { el: "select" } },
  { prop: "chapters", label: t("manager.catalog.coverage"), minWidth: 150 },
  { prop: "grades", label: t("manager.catalog.grade"), minWidth: 105 },
  { prop: "sort_no", label: t("common.field.sort"), minWidth: 70 },
  { prop: "updated_at", label: t("common.field.updated_at"), cellType: "datetime", minWidth: 170 },
  {
    prop: "enabled",
    label: t("common.field.status"),
    minWidth: 90,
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
        label: t("manager.catalog.add_child"),
        icon: CirclePlus,
        type: "primary",
        link: true,
        hidden: scope => !BUTTONS.value.saveKnowledgePoint || !scope.row.enabled,
        onClick: scope => openDialog(undefined, false, scope.row.id)
      },
      {
        label: t("common.action.edit"),
        icon: EditPen,
        type: "primary",
        link: true,
        hidden: () => !BUTTONS.value.saveKnowledgePoint,
        onClick: scope => openDialog(scope.row.id)
      },
      {
        label: t("common.action.detail"),
        icon: View,
        type: "primary",
        link: true,
        onClick: scope => openDialog(scope.row.id, true)
      }
    ]
  }
]);

/** 目录一次返回，同一知识点在列表只占一行。 */
async function requestPointTable(params: TreeSearch & { subject_id?: string }) {
  const result = await defSubjectInfoService.GetTeachingCatalog({});
  catalog.value = result;
  const rows = result.points
    .filter(row => !params.subject_id || row.subject_id === params.subject_id)
    .map(row => {
      const links = coverage.value.get(row.id) ?? [];
      return {
        ...row,
        chapters: Array.from(new Set(links.map(link => link.chapter))).join("、"),
        grades: Array.from(new Set(links.map(link => link.grade))).join("、")
      };
    });
  return treeTable(rows, params, row => [row.code, row.chapters, row.grades]);
}

/** 打开前重读目录，以当前有效记录回填，失效记录不得转为新增。 */
async function openDialog(id?: string, view = false, parentId?: string) {
  await dialog.value?.open({
    load: () => defSubjectInfoService.GetTeachingCatalog({}),
    commit: result => {
      catalog.value = result;
      const row = result.points.find(item => item.id === (id || parentId));
      if ((id && !row) || (parentId && !row?.enabled)) {
        closeDialog();
        ElMessage.warning(t("manager.catalog.missing"));
        table.value?.getTableList();
        return;
      }
      readonly.value = view;
      if (row && id) {
        const { subject_id, parent_id, code, name, sort_no, enabled } = row;
        Object.assign(form, { id, subject_id, parent_id, code, name, sort_no, enabled });
      } else Object.assign(form, empty, { subject_id: row?.subject_id ?? "", parent_id: parentId ?? "0" });
    }
  });
}

/** 关闭时移除上一次操作的校验和表单状态。 */
function closeDialog() {
  dialog.value?.close();
  dialog.value?.clearValidate();
  Object.assign(form, empty);
}

/** 保存知识点并刷新覆盖关系。 */
async function submit() {
  if (saving.value || readonly.value || !BUTTONS.value.saveKnowledgePoint) return;
  saving.value = true;
  try {
    await defSubjectKnowledgePointService.SaveKnowledgePoint({ ...form });
    ElMessage.success(t("common.message.save_success"));
    closeDialog();
    table.value?.getTableList();
  } finally {
    saving.value = false;
  }
}
</script>
