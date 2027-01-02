<template>
  <div class="table-box">
    <el-skeleton v-if="!filtersReady" :rows="4" animated />
    <ProTable v-else ref="table" row-key="id" :columns="columns" :request-api="requestGradingTable">
      <template #tableHeader>
        <el-space wrap>
          <el-select
            v-model="target"
            clearable
            filterable
            style="width: 240px"
            :placeholder="t('manager.teaching.task')"
            @change="table?.search()"
          >
            <el-option-group :label="t('manager.teaching.homework')"
              ><el-option v-for="h in homes" :key="h.id" :label="h.title" :value="'h' + h.id"
            /></el-option-group>
            <el-option-group :label="t('manager.teaching.exam')"
              ><el-option v-for="e in exams" :key="e.id" :label="e.title" :value="'e' + e.id"
            /></el-option-group>
          </el-select>
          <el-button
            v-if="result && router.hasRoute('ReportClass')"
            :disabled="!!target && !reportTask"
            :icon="DataAnalysis"
            @click="openReport"
          >
            {{ t("manager.report.viewReport") }}
          </el-button>
        </el-space>
      </template>
    </ProTable>
    <GradingDialog ref="dialog" @saved="table?.getTableList()" />
    <ReleaseDialog ref="release" />
  </div>
</template>
<script setup lang="ts">
import { defAnswerAttemptService } from "@manager/admin-module/api/manager/admin/v1/answer_attempt";
import { ref, computed, onMounted, watch } from "vue";
import { DataAnalysis, EditPen, View, Promotion } from "@element-plus/icons-vue";
import { t } from "@liujitcn/kratos-admin-core";
import { useAuthButtons } from "@liujitcn/kratos-admin-core/auth";
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import type { ColumnProps, ProTableInstance } from "@liujitcn/kratos-admin-core/components/ProTable/interface";
import { buildPageRequest } from "@liujitcn/kratos-admin-core/table";
import type { PageGradingQueueRequest } from "@manager/admin-module/rpc/manager/admin/v1/answer_attempt";
import { options, points, reportTaskQuery, useTeaching, useTasks } from "../../homework/common";
import { selectionId } from "../../selection";
import GradingDialog from "./GradingDialog.vue";
import ReleaseDialog from "./ReleaseDialog.vue";
const props = defineProps<{ result?: boolean }>();
const { BUTTONS } = useAuthButtons();
const { classes, subjects, ready: catalogReady } = useTeaching();
const { tasks: homes, ready: homesReady } = useTasks(false);
const { tasks: exams, ready: examsReady } = useTasks(true);
const route = useRoute();
const router = useRouter();
const linkedRoom = selectionId(route.query.classroom_id);
const linkedSubject = selectionId(route.query.subject_id);
const linkedHomework = selectionId(route.query.homework_id);
const linkedExam = selectionId(route.query.session_id);
const filtersReady = computed(
  () =>
    ((!linkedRoom && !linkedSubject) || catalogReady.value) &&
    (linkedHomework ? homesReady.value : !linkedExam || examsReady.value)
);
const target = ref("");
watch(filtersReady, ready => {
  if (!ready) return;
  if (linkedHomework && homes.value.some(task => task.id === linkedHomework)) target.value = "h" + linkedHomework;
  else if (!linkedHomework && linkedExam && exams.value.some(task => task.id === linkedExam)) target.value = "e" + linkedExam;
});
const reportTask = computed(() =>
  target.value?.startsWith("h")
    ? homes.value.find(task => "h" + task.id === target.value)
    : exams.value.find(task => "e" + task.id === target.value)
);
const table = ref<ProTableInstance>();
const dialog = ref<InstanceType<typeof GradingDialog>>();
const release = ref<InstanceType<typeof ReleaseDialog>>();
onMounted(() => {
  const id = selectionId(route.query.attempt_id);
  if (!props.result && id) void dialog.value?.open(id, true);
});
const gradingStatuses = computed(() => options("attempt").slice(1, 3));
const linkedStatus = Number(route.query.status);
const columns = computed<ColumnProps[]>(() => [
  { prop: "title", label: t("manager.teaching.task"), minWidth: 175 },
  {
    prop: "classroom_id",
    label: t("manager.teaching.room"),
    minWidth: 112,
    enum: classes.value,
    search: { el: "select", defaultValue: classes.value.find(item => item.value === linkedRoom)?.value }
  },
  {
    prop: "subject_id",
    label: t("manager.teaching.subject"),
    minWidth: 90,
    enum: subjects.value,
    search: { el: "select", defaultValue: subjects.value.find(item => item.value === linkedSubject)?.value }
  },
  { prop: "name", label: t("manager.teaching.student"), minWidth: 100, search: { el: "input" } },
  { prop: "channel", label: t("manager.teaching.channel"), enum: options("channel"), minWidth: 120, search: { el: "select" } },
  {
    prop: "status",
    label: t("common.field.status"),
    enum: options("attempt"),
    minWidth: 100,
    tag: true,
    search: props.result
      ? undefined
      : {
          el: "select",
          enum: gradingStatuses.value,
          defaultValue: gradingStatuses.value.find(item => item.value === linkedStatus)?.value
        }
  },
  { prop: "submitted_at", label: t("manager.teaching.submittedAt"), minWidth: 168, cellType: "datetime" },
  { prop: "total_score", label: t("manager.teaching.total"), minWidth: 80, render: ({ row }) => points(row.total_score) },
  { prop: "grading_version", label: t("manager.teaching.version"), minWidth: 80 },
  {
    prop: "operation",
    label: t("common.field.operation"),
    cellType: "actions",
    minWidth: 208,
    actions: [
      {
        label: t("manager.teaching.attempt"),
        icon: View,
        link: true,
        type: "primary",
        onClick: ({ row }) => dialog.value?.open(row.id, true)
      },
      {
        label: props.result ? t("manager.teaching.regrade") : t("manager.teaching.mark"),
        icon: EditPen,
        link: true,
        type: "primary",
        hidden: ({ row }) =>
          row.purpose === 3 || (props.result ? !BUTTONS.value.regradeAttempt : row.status !== 2 || !BUTTONS.value.gradeAttempt),
        onClick: ({ row }) => dialog.value?.open(row.id, false)
      },
      {
        label: t("manager.teaching.release"),
        icon: Promotion,
        link: true,
        type: "primary",
        hidden: ({ row }) => !props.result || !BUTTONS.value[row.source_kind === 3 ? "releaseExam" : "releaseHomework"],
        onClick: ({ row }) => release.value?.open(row.task_id, row.source_kind === 3)
      }
    ]
  }
]);
/** 来源只传作业或场次中的一种，结果页固定已终评。 */
async function requestGradingTable(params: PageGradingQueueRequest) {
  const result = await defAnswerAttemptService.PageGradingQueue({
    ...buildPageRequest(params),
    name: params.name ?? "",
    status: props.result ? 3 : params.status,
    homework_id: target.value?.startsWith("h") ? target.value.slice(1) : undefined,
    session_id: target.value?.startsWith("e") ? target.value.slice(1) : undefined
  });
  return { data: { list: result.items, total: Number(result.total) } };
}

/** 已选择任务时查看该任务的学情，否则沿用结果表的班级和学科。 */
function openReport() {
  const filters = table.value?.searchParam;
  const query = reportTask.value
    ? reportTaskQuery(reportTask.value)
    : { classroom_id: filters?.classroom_id, subject_id: filters?.subject_id };
  void router.push({ name: "ReportClass", query });
}
</script>
