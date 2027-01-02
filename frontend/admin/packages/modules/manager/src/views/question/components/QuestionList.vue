<template>
  <div class="table-box">
    <ProTable
      ref="table"
      row-key="id"
      :columns="columns"
      :header-actions="actions"
      :request-api="requestQuestionTable"
      :init-param="initial"
    />
    <QuestionEditor ref="editor" @saved="refresh" />
    <ProDrawer
      v-model="visible"
      :title="t('manager.question.history')"
      size="min(920px, 100%)"
      destroy-on-close
      @closed="data = undefined"
    >
      <template v-if="data?.version && data.question">
        <el-space wrap>
          <el-select v-model="chosen" style="width: 180px" @change="selectVersion">
            <el-option
              v-for="item in data.versions"
              :key="item.id"
              :value="item.id"
              :label="'V' + item.version_no + ' · ' + stages[item.status - 1]?.label"
            />
          </el-select>
          <el-tag type="info">{{ t("manager.question.refs", { count: data.references }) }}</el-tag>
          <el-button v-if="data.question.writable && BUTTONS.saveQuestionDraft" @click="restore">{{
            t("manager.question.restore")
          }}</el-button>
        </el-space>
        <el-table :data="differences" border class="compare" :row-class-name="highlight">
          <el-table-column prop="field" :label="t('manager.question.field')" width="120" />
          <el-table-column
            v-if="current && current.id !== chosen"
            prop="before"
            :label="t('manager.question.live') + ' · V' + current.version_no"
            min-width="180"
          />
          <el-table-column prop="after" :label="'V' + data.version.version_no" min-width="180" />
        </el-table>
        <el-descriptions :column="1" border>
          <el-descriptions-item :label="t('manager.question.reason')">{{ data.version.reason || "—" }}</el-descriptions-item>
          <el-descriptions-item v-if="data.version.reviewed_at" :label="t('manager.question.reviewed')">{{
            data.version.reviewed_at
          }}</el-descriptions-item>
        </el-descriptions>
        <el-input
          v-if="canReview"
          v-model="reason"
          class="reason"
          type="textarea"
          :placeholder="t('manager.question.reasonHint')"
          maxlength="255"
          show-word-limit
        />
      </template>
      <template v-if="canReview" #footer>
        <el-button type="danger" plain :loading="busy" @click="review(false)">{{ t("manager.question.reject") }}</el-button>
        <el-button type="primary" :loading="busy" @click="review(true)">{{ t("manager.question.approve") }}</el-button>
      </template>
    </ProDrawer>
  </div>
</template>
<script setup lang="ts">
import { defQuestionItemService } from "@manager/admin-module/api/manager/admin/v1/question_item";
import { defQuestionVersionService } from "@manager/admin-module/api/manager/admin/v1/question_version";
import { computed, ref } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import { useAuthButtons } from "@liujitcn/kratos-admin-core/auth";
import ProDrawer from "@liujitcn/kratos-admin-core/components/Dialog/ProDrawer.vue";
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import type { ColumnProps, HeaderActionProps, ProTableInstance } from "@liujitcn/kratos-admin-core/components/ProTable/interface";
import { buildPageRequest } from "@liujitcn/kratos-admin-core/table";
import {
  PageQuestionsRequest,
  type GetQuestionResponse,
  type QuestionSummary,
  type VersionDetail
} from "@manager/admin-module/rpc/manager/admin/v1/question_item";
import { kinds, levels, stages, useQuestionCatalog } from "../shared";
import QuestionEditor from "./QuestionEditor.vue";
import { selectionId } from "../../selection";
const props = defineProps<{ audit: boolean }>();
const { BUTTONS } = useAuthButtons();
const route = useRoute();
const initial = computed(() => ({ bank_id: selectionId(route.query.bank_id), point_id: selectionId(route.query.point_id) }));
const { bankOptions, grades, points, catalog } = useQuestionCatalog();
const editor = ref<InstanceType<typeof QuestionEditor>>();
const table = ref<ProTableInstance>();
const visible = ref(false),
  busy = ref(false);
const data = ref<GetQuestionResponse>();
const chosen = ref(""),
  reason = ref("");
const current = computed(() => data.value?.versions.find(x => x.id === data.value?.question?.current_version_id));
const canReview = computed(
  () =>
    props.audit &&
    BUTTONS.value.reviewQuestionVersion &&
    data.value?.question?.writable &&
    chosen.value === data.value.versions[0]?.id &&
    (data.value.version?.status ?? 3) < 3
);
const actions = computed<HeaderActionProps[]>(() =>
  props.audit
    ? []
    : [
        {
          label: t("manager.question.newItem"),
          type: "primary",
          icon: Plus,
          hidden: () => !BUTTONS.value.saveQuestionDraft,
          onClick: () => editor.value?.open(undefined, undefined, initial.value.bank_id)
        }
      ]
);
const columns = computed<ColumnProps[]>(() => [
  { prop: "stem", label: t("manager.question.stem"), minWidth: 220, search: { el: "input", key: "keyword" } },
  { prop: "bank_id", label: t("manager.question.bank"), enum: bankOptions.value, minWidth: 120, search: { el: "select" } },
  {
    prop: "grade_id",
    label: t("manager.catalog.grade"),
    enum: grades.value.map(x => ({ label: x.name, value: x.id })),
    minWidth: 110,
    search: { el: "select" }
  },
  { prop: "kind", label: t("manager.question.kind"), enum: kinds.value, minWidth: 95, search: { el: "select" } },
  {
    prop: "point_ids",
    label: t("manager.question.points"),
    minWidth: 138,
    render: ({ row }) => pointNames(row.point_ids),
    search: {
      key: "point_id",
      el: "select",
      enum: points.value.map(x => ({ label: x.name, value: x.id })),
      props: { filterable: true }
    }
  },
  { prop: "difficulty", label: t("manager.question.difficulty"), enum: levels, minWidth: 75, search: { el: "select" } },
  {
    prop: "source",
    label: t("manager.question.source"),
    enum: [t("manager.question.manual"), t("manager.question.file"), t("manager.question.ai"), t("manager.question.rule")].map(
      (label, i) => ({ label, value: i + 1 })
    ),
    minWidth: 96,
    search: { el: "select" }
  },
  { prop: "version_no", label: t("manager.question.version"), width: 80 },
  {
    prop: "version_status",
    label: t("manager.question.stage"),
    enum: stages.value,
    tag: true,
    minWidth: 112,
    search: { el: "select", defaultValue: props.audit ? 2 : undefined }
  },
  {
    prop: "status",
    label: t("common.field.status"),
    enum: [t("manager.question.draft"), t("manager.question.live"), t("manager.question.archived")].map((label, i) => ({
      label,
      value: i + 1
    })),
    minWidth: 105,
    tag: true,
    search: { el: "select" }
  },
  {
    prop: "operation",
    label: t("common.field.operation"),
    cellType: "actions",
    minWidth: props.audit ? 120 : 235,
    actions: [
      {
        label: t("common.action.edit"),
        type: "primary",
        icon: EditPen,
        link: true,
        hidden: ({ row }) => props.audit || !row.writable || !BUTTONS.value.saveQuestionDraft,
        onClick: ({ row }) => editor.value?.open(row.id)
      },
      {
        label: props.audit ? t("manager.question.audit") : t("manager.question.history"),
        type: "primary",
        icon: View,
        link: true,
        onClick: ({ row }) => show(row.id, row.version_id)
      },
      {
        label: t("manager.question.archive"),
        type: "danger",
        link: true,
        icon: SwitchButton,
        hidden: ({ row }) => props.audit || !row.writable || !BUTTONS.value.archiveQuestion,
        onClick: ({ row }) => archive(row as QuestionSummary)
      }
    ]
  }
]);
/** 显示历史知识点时允许使用已停用的名称。 */
function pointNames(ids: string[]) {
  return ids.map(id => catalog.value?.points.find(x => x.id === id)?.name ?? id).join(" · ");
}
/** 当前正式版与选中版本做逐字段比较。 */
function fields(v?: VersionDetail) {
  return v
    ? [
        kinds.value[v.kind - 1]?.label,
        String(v.difficulty),
        pointNames(v.point_ids),
        v.material,
        v.stem,
        v.options.map(x => x.id + ". " + x.content).join("\n"),
        v.answer_key.join(" | "),
        v.rubric,
        v.explanation
      ]
    : [];
}
const differences = computed(() => {
  const before = fields(current.value),
    after = fields(data.value?.version);
  return [
    t("manager.question.kind"),
    t("manager.question.difficulty"),
    t("manager.question.points"),
    t("manager.question.material"),
    t("manager.question.stem"),
    t("manager.question.options"),
    t("manager.question.answer"),
    t("manager.question.rubric"),
    t("manager.question.explanation")
  ].map((field, i) => ({ field, before: before[i], after: after[i] }));
});
/** 仅在有正式版时高亮变化。 */
function highlight({ row }: { row: { before?: string; after?: string } }) {
  return current.value && row.before !== row.after ? "changed" : "";
}
/** 筛选题目及指定审核状态。 */
async function requestQuestionTable(params: PageQuestionsRequest) {
  const result = await defQuestionItemService.PageQuestions(PageQuestionsRequest.fromJSON(buildPageRequest(params)));
  return { data: { list: result.items, total: result.total } };
}
/** 查看版本和当前授权下的引用数。 */
async function show(id: string, version_id: string) {
  const result = await defQuestionItemService.GetQuestion({ id, version_id });
  data.value = result;
  reason.value = "";
  chosen.value = result.versions.find(item => item.id === (result.version?.id ?? version_id))?.id ?? "";
  visible.value = true;
}
/** 历史版本只读，不能直接成为正式版。 */
async function selectVersion(id: string) {
  if (data.value?.question) await show(data.value.question.id, id);
}
/** 以历史版为基础打开新草稿。 */
async function restore() {
  await editor.value?.open(data.value?.question?.id, data.value?.version);
  visible.value = false;
}
/** 写操作后重新查询当前筛选页。 */
function refresh() {
  table.value?.getTableList();
}
/** 审核只允许最新修订，退回需说明原因。 */
async function review(approve: boolean) {
  if (!data.value?.question || !canReview.value || busy.value) return;
  if (!approve && !reason.value) {
    ElMessage.warning(t("manager.question.reasonHint"));
    return;
  }
  busy.value = true;
  try {
    await defQuestionVersionService.ReviewQuestionVersion({
      id: chosen.value,
      approve,
      reason: reason.value,
      revision: data.value.question.revision,
      request_id: crypto.randomUUID()
    });
    visible.value = false;
    refresh();
    ElMessage.success(t("common.message.save_success"));
  } finally {
    busy.value = false;
  }
}
/** 归档只停止后续使用。 */
async function archive(row: QuestionSummary) {
  await ElMessageBox.confirm(
    t("manager.question.confirmArchive", { name: row.stem.slice(0, 80) }),
    t("manager.question.archive"),
    { type: "warning" }
  );
  await defQuestionItemService.ArchiveQuestion({ id: row.id, revision: row.revision });
  refresh();
}
</script>
<style scoped lang="scss">
.compare,
.reason {
  margin: 16px 0;
}
.compare :deep(.cell) {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.compare :deep(.changed) {
  --el-table-tr-bg-color: var(--el-color-warning-light-9);
}
</style>
