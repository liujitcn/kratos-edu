<template>
  <div class="table-box">
    <ProTable
      ref="table"
      :key="kind"
      row-key="id"
      :columns="columns"
      :header-actions="headerActions"
      :request-api="requestTextbookTable"
      :default-expand-all="true"
      :tree-props="{ children: 'children' }"
    >
      <template #tableHeader>
        <el-segmented v-model="kind" class="catalog-kind" :options="kinds" @change="closeDialog" />
      </template>
    </ProTable>
    <FormDialog
      ref="dialog"
      v-model="visible"
      :title="title"
      width="620px"
      label-width="auto"
      :model="isBook ? book : chapter"
      :fields="fields"
      :form-props="{ disabled: readonly || saving }"
      :confirm-loading="saving"
      :close-on-click-modal="!saving"
      :close-on-press-escape="!saving"
      @confirm="submit"
      @close="closeDialog"
    >
      <template v-if="readonly" #footer>
        <el-button @click="closeDialog">{{ t("common.action.close") }}</el-button>
      </template>
    </FormDialog>
  </div>
</template>

<script setup lang="ts">
import { defSubjectChapterService } from "@manager/admin-module/api/manager/admin/v1/subject_chapter";
import { defSubjectInfoService } from "@manager/admin-module/api/manager/admin/v1/subject_info";
import { defSubjectTextbookService } from "@manager/admin-module/api/manager/admin/v1/subject_textbook";
import { computed, reactive, ref, shallowRef } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import { useAuthButtons } from "@liujitcn/kratos-admin-core/auth";
import FormDialog from "@liujitcn/kratos-admin-core/components/Dialog/FormDialog.vue";
import type { ProFormField } from "@liujitcn/kratos-admin-core/components/ProForm/interface";
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import type { ColumnProps, HeaderActionProps, ProTableInstance } from "@liujitcn/kratos-admin-core/components/ProTable/interface";
import { buildPageRequest } from "@liujitcn/kratos-admin-core/table";
import type { GetTeachingCatalogResponse } from "@manager/admin-module/rpc/manager/admin/v1/subject_info";
import type { SaveChapterRequest } from "@manager/admin-module/rpc/manager/admin/v1/subject_chapter";
import type { SaveTextbookRequest } from "@manager/admin-module/rpc/manager/admin/v1/subject_textbook";
import { nodeFields, parentField, selectField, statusOptions, textbookLabel, textField, treeTable } from "../tree";
import type { TreeSearch } from "../tree";

defineOptions({ name: "SubjectTextbook", inheritAttrs: false });

const { BUTTONS } = useAuthButtons();
const table = ref<ProTableInstance>();
const dialog = ref<InstanceType<typeof FormDialog>>();
const catalog = shallowRef<GetTeachingCatalogResponse>();
const kind = ref<"chapter" | "textbook">("chapter");
const isBook = computed(() => kind.value === "textbook");
const kinds = computed(() => [
  { label: t("manager.catalog.chapter"), value: "chapter" },
  { label: t("manager.catalog.textbook"), value: "textbook" }
]);
const canSave = computed(() => (isBook.value ? BUTTONS.value.saveTextbook : BUTTONS.value.saveChapter));
const resource = computed(() => (isBook.value ? t("manager.catalog.textbook") : t("manager.catalog.chapter")));
const visible = ref(false);
const readonly = ref(false);
const saving = ref(false);
const emptyBook: SaveTextbookRequest = {
  id: undefined,
  subject_id: "",
  grade_id: "",
  name: "",
  edition: "",
  volume: "",
  enabled: true
};
const emptyChapter: SaveChapterRequest = {
  id: undefined,
  textbook_id: "",
  parent_id: "0",
  name: "",
  sort_no: 1,
  point_ids: [],
  enabled: true
};
const book = reactive({ ...emptyBook });
const chapter = reactive({ ...emptyChapter });
const title = computed(() => {
  if (readonly.value) return t("manager.catalog.detail", { resource: resource.value });
  return t((isBook.value ? book.id : chapter.id) ? "common.action.edit_resource" : "common.action.create_resource", {
    resource: resource.value
  });
});
const subjects = computed(() =>
  (catalog.value?.subjects ?? []).map(row => ({ label: row.name, value: row.id, disabled: !row.enabled }))
);
const grades = computed(() =>
  (catalog.value?.grades ?? []).map(row => ({ label: row.name, value: row.id, disabled: !row.enabled }))
);
const books = computed(() =>
  (catalog.value?.textbooks ?? []).map(row => ({
    label: [
      textbookLabel(row),
      grades.value.find(g => g.value === row.grade_id)?.label,
      subjects.value.find(s => s.value === row.subject_id)?.label
    ].join(" · "),
    value: row.id,
    disabled: !row.enabled
  }))
);
const points = computed(() => {
  const subjectId = catalog.value?.textbooks.find(row => row.id === chapter.textbook_id)?.subject_id;
  return (catalog.value?.points ?? [])
    .filter(row => row.subject_id === subjectId)
    .map(row => ({
      label: row.name + " · " + row.code,
      value: row.id,
      disabled: !row.enabled
    }));
});

/** 教材和章节分别按独立按钮权限维护。 */
const headerActions = computed<HeaderActionProps[]>(() => [
  {
    label: t("common.action.create_resource", { resource: resource.value }),
    type: "primary",
    icon: Plus,
    hidden: () => !canSave.value,
    onClick: () => openDialog()
  }
]);

/** 教材显示版本与册次，章节树显示教材名称及关联的知识点。 */
const columns = computed<ColumnProps[]>(() => {
  const middle: ColumnProps[] = isBook.value
    ? [
        { prop: "edition", label: t("manager.catalog.edition"), minWidth: 130 },
        { prop: "volume", label: t("manager.catalog.volume"), minWidth: 95 }
      ]
    : [
        { prop: "book_label", label: t("manager.catalog.edition"), minWidth: 170 },
        { prop: "point_label", label: t("manager.catalog.point"), minWidth: 150 },
        { prop: "sort_no", label: t("common.field.sort"), minWidth: 70 }
      ];
  return [
    {
      prop: "name",
      label: resource.value,
      align: "left",
      minWidth: 200,
      search: { el: "input", key: "keyword", label: t("manager.catalog.keyword") }
    },
    ...middle,
    { prop: "subject_id", label: t("manager.catalog.subject"), enum: subjects.value, minWidth: 100, search: { el: "select" } },
    { prop: "grade_id", label: t("manager.catalog.grade"), enum: grades.value, minWidth: 100, search: { el: "select" } },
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
          hidden: scope => isBook.value || !canSave.value || !scope.row.enabled,
          onClick: scope => openDialog(undefined, false, scope.row.id)
        },
        {
          label: t("common.action.edit"),
          icon: EditPen,
          type: "primary",
          link: true,
          hidden: () => !canSave.value,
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
  ];
});

/** 切换教材时清除原教材的父章节及学科关联。 */
function changeBook() {
  chapter.parent_id = "0";
  chapter.point_ids = [];
}

/** 修改已有教材时保留原学科与年级，章节限在当前版本内调整层级。 */
const fields = computed<ProFormField[]>(() =>
  isBook.value
    ? [
        textField("name", t("manager.catalog.textbook"), 128),
        selectField("subject_id", t("manager.catalog.subject"), subjects.value, !!book.id),
        selectField("grade_id", t("manager.catalog.grade"), grades.value, !!book.id),
        { ...textField("edition", t("manager.catalog.edition"), 64), labelTooltip: t("manager.catalog.edition_hint") },
        textField("volume", t("manager.catalog.volume"), 32),
        { prop: "enabled", label: t("common.field.status"), component: "radio-group", options: statusOptions.value }
      ]
    : [
        selectField("textbook_id", t("manager.catalog.textbook"), books.value, !!chapter.id, changeBook),
        parentField(
          (catalog.value?.chapters ?? []).filter(row => row.textbook_id === chapter.textbook_id),
          chapter.id,
          chapter.enabled
        ),
        textField("name", t("manager.catalog.chapter"), 128),
        {
          prop: "point_ids",
          label: t("manager.catalog.point"),
          component: "select",
          props: { multiple: true, multipleLimit: 100, filterable: true },
          options: points.value
            .filter(row => !row.disabled || chapter.point_ids.includes(row.value))
            .map(row => ({
              ...row,
              disabled: false,
              label: row.disabled ? row.label + " · " + t("common.status.disabled") : row.label
            }))
        },
        ...nodeFields.value
      ]
);

/** 批量映射目录再筛选，教材以记录分页，章节以同级根节点分页。 */
async function requestTextbookTable(params: TreeSearch & { subject_id?: string; grade_id?: string }) {
  const result = await defSubjectInfoService.GetTeachingCatalog({});
  catalog.value = result;
  const filtered = result.textbooks.filter(
    row => (!params.subject_id || row.subject_id === params.subject_id) && (!params.grade_id || row.grade_id === params.grade_id)
  );
  if (isBook.value) {
    const { page_num, page_size, keyword, enabled } = buildPageRequest(params);
    const search = keyword?.toLowerCase();
    const rows = filtered.filter(
      row =>
        (typeof enabled !== "boolean" || row.enabled === enabled) &&
        (!search || textbookLabel(row).toLowerCase().includes(search))
    );
    const start = (page_num - 1) * page_size;
    return { data: { list: rows.slice(start, start + page_size), total: rows.length } };
  }
  const byID = new Map(filtered.map(row => [row.id, row]));
  const names = new Map(result.points.map(row => [row.id, row.name]));
  const rows = result.chapters.flatMap(row => {
    const owner = byID.get(row.textbook_id);
    return owner
      ? [
          {
            ...row,
            book_label: textbookLabel(owner),
            subject_id: owner.subject_id,
            grade_id: owner.grade_id,
            point_label: row.point_ids.map(id => names.get(id)).join("、")
          }
        ]
      : [];
  });
  return treeTable(rows, params, row => [row.book_label, row.point_label]);
}

/** 新增、编辑和详情均从当前目录读取有效记录与回显选项。 */
async function openDialog(id?: string, view = false, parentId?: string) {
  const isTextbook = isBook.value;
  await dialog.value?.open({
    load: () => defSubjectInfoService.GetTeachingCatalog({}),
    commit: result => {
      catalog.value = result;
      readonly.value = view;
      if (isTextbook) {
        const row = result.textbooks.find(item => item.id === id);
        if (!id || row) {
          if (row) {
            const { subject_id, grade_id, name, edition, volume, enabled } = row;
            Object.assign(book, { id, subject_id, grade_id, name, edition, volume, enabled });
          } else Object.assign(book, emptyBook);
          return;
        }
      } else {
        const row = result.chapters.find(item => item.id === (id || parentId));
        if (row && id) {
          const { textbook_id, parent_id, name, sort_no, point_ids, enabled } = row;
          Object.assign(chapter, { id, textbook_id, parent_id, name, sort_no, point_ids: [...point_ids], enabled });
          return;
        }
        if (!id && (!parentId || row?.enabled)) {
          const owner = result.textbooks.find(item => item.enabled && (!row || item.id === row.textbook_id));
          if (owner) {
            Object.assign(chapter, emptyChapter, { textbook_id: owner.id, parent_id: parentId ?? "0", point_ids: [] });
            return;
          }
          closeDialog();
          ElMessage.warning(t("manager.catalog.book_missing"));
          return;
        }
      }
      closeDialog();
      ElMessage.warning(t("manager.catalog.missing"));
      table.value?.getTableList();
    }
  });
}

/** 关闭弹窗时清除选项关联和校验。 */
function closeDialog() {
  dialog.value?.close();
  dialog.value?.clearValidate();
  Object.assign(book, emptyBook);
  Object.assign(chapter, emptyChapter, { point_ids: [] });
}

/** 仅发送可编辑字段，停用的历史关联需明确移除。 */
async function submit() {
  if (saving.value || readonly.value || !canSave.value) return;
  if (!isBook.value && chapter.point_ids.some(id => !points.value.some(row => row.value === id && !row.disabled))) {
    ElMessage.warning(t("manager.catalog.disabled_point"));
    return;
  }
  saving.value = true;
  try {
    if (isBook.value) await defSubjectTextbookService.SaveTextbook({ ...book });
    else await defSubjectChapterService.SaveChapter({ ...chapter });
    ElMessage.success(t("common.message.save_success"));
    closeDialog();
    table.value?.getTableList();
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
