<template>
  <div class="table-box">
    <ProTable ref="table" :key="id" row-key="id" :columns="columns" :request-api="requestCandidatesTable">
      <template #tableHeader>
        <el-space wrap>
          <el-select v-model="id" style="width: 235px" :placeholder="t('manager.teaching.session')" filterable
            ><el-option v-for="e in tasks" :key="e.id" :value="e.id" :label="e.title"
          /></el-select>
          <template v-if="current && 'mode' in current">
            <el-tag>{{ options("mode")[current.mode - 1]?.label }}</el-tag>
            <span>{{ dateText(current.starts_at) }} — {{ dateText(current.ends_at) }}</span>
            <el-button v-if="result && BUTTONS.releaseExam" type="primary" :icon="Promotion" @click="release?.open(id, true)">{{
              t("manager.teaching.release")
            }}</el-button>
            <el-button v-if="result && router.hasRoute('ReportClass')" :icon="DataAnalysis" @click="openReport">
              {{ t("manager.report.viewReport") }}
            </el-button>
          </template>
        </el-space>
      </template>
    </ProTable>
    <ProDialog
      v-model="visible"
      :title="selected?.name"
      width="min(670px,96%)"
      :confirm-text="t('manager.teaching.makeup')"
      :confirm-loading="submitting"
      destroy-on-close
      @confirm="grant"
    >
      <el-form label-width="auto" :disabled="submitting">
        <el-form-item :label="t('manager.teaching.extra')"
          ><el-input-number v-model="extra" :min="1" :max="100" :precision="0"
        /></el-form-item>
        <el-form-item :label="t('manager.teaching.window')"
          ><el-date-picker v-model="period" type="datetimerange"
        /></el-form-item>
        <el-form-item :label="t('manager.teaching.reason')"
          ><el-input v-model="reason" type="textarea" maxlength="255"
        /></el-form-item>
      </el-form>
    </ProDialog>
    <el-dialog v-model="history" :title="selected?.name" width="min(540px,95%)">
      <el-space wrap
        ><el-button v-for="(a, i) in selected?.attempt_ids" :key="a" :icon="View" @click="dialog?.open(a, true)"
          >{{ t("manager.teaching.attempt") }} {{ (selected?.attempt_ids.length ?? 0) - i }}</el-button
        ></el-space
      >
    </el-dialog>
    <GradingDialog ref="dialog" />
    <ReleaseDialog ref="release" @saved="refresh" />
    <SchoolMode ref="mode" />
  </div>
</template>
<script setup lang="ts">
import { defExamCandidateService } from "@manager/admin-module/api/manager/admin/v1/exam_candidate";
import { computed, ref } from "vue";
import { DataAnalysis, Promotion, View, Monitor, Timer } from "@element-plus/icons-vue";
import { t } from "@liujitcn/kratos-admin-core";
import { useAuthButtons } from "@liujitcn/kratos-admin-core/auth";
import ProDialog from "@liujitcn/kratos-admin-core/components/Dialog/ProDialog.vue";
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import type { ColumnProps, ProTableInstance } from "@liujitcn/kratos-admin-core/components/ProTable/interface";
import { buildPageRequest } from "@liujitcn/kratos-admin-core/table";
import type { PageCandidatesRequest, ExamCandidate } from "@manager/admin-module/rpc/manager/admin/v1/exam_candidate";
import { dateText, options, points, reportTaskQuery, requestId, useTasks } from "../../homework/common";
import GradingDialog from "../../answer/components/GradingDialog.vue";
import ReleaseDialog from "../../answer/components/ReleaseDialog.vue";
import SchoolMode from "./SchoolMode.vue";
const props = defineProps<{ result?: boolean }>();
const { BUTTONS } = useAuthButtons();
const router = useRouter();
const { id, tasks, current, refresh } = useTasks(true);
const exam = computed(() => (current.value && "mode" in current.value ? current.value : undefined));
const table = ref<ProTableInstance>();
const dialog = ref<InstanceType<typeof GradingDialog>>();
const release = ref<InstanceType<typeof ReleaseDialog>>();
const mode = ref<InstanceType<typeof SchoolMode>>();
const selected = ref<ExamCandidate>();
const history = ref(false);
const visible = ref(false);
const submitting = ref(false);
const period = ref<Date[]>([]);
const extra = ref(1);
const reason = ref("");
const columns = computed<ColumnProps[]>(() => [
  { prop: "student_no", label: t("manager.teaching.no"), minWidth: 90 },
  { prop: "name", label: t("manager.teaching.student"), minWidth: 120, search: { el: "input" } },
  {
    prop: "used_attempts",
    label: t("manager.teaching.attempts"),
    minWidth: 90,
    render: ({ row }) => row.used_attempts + " / " + ((exam.value?.max_attempts ?? 0) + row.extra_attempts)
  },
  {
    prop: "status",
    label: t("common.field.status"),
    enum: options("candidate"),
    tag: true,
    minWidth: 106,
    search: { el: "select" }
  },
  { prop: "makeup_start", label: t("manager.teaching.makeupStarts"), cellType: "datetime", minWidth: 170 },
  { prop: "makeup_end", label: t("manager.teaching.makeupEnds"), cellType: "datetime", minWidth: 170 },
  { prop: "total_score", label: t("manager.teaching.score"), minWidth: 96, render: ({ row }) => points(row.total_score) },
  {
    prop: "operation",
    label: t("common.field.operation"),
    cellType: "actions",
    minWidth: 230,
    actions: [
      {
        label: t("manager.teaching.attempt"),
        icon: View,
        type: "primary",
        link: true,
        hidden: ({ row }) => row.attempt_ids.length === 0 || row.status === 2,
        onClick: ({ row }) => {
          selected.value = row as ExamCandidate;
          history.value = true;
        }
      },
      {
        label: t("manager.teaching.device"),
        icon: Monitor,
        type: "primary",
        link: true,
        hidden: ({ row }) => props.result || exam.value?.mode !== 2 || !BUTTONS.value.openStudyMode || !row.can_handoff,
        onClick: ({ row }) => mode.value?.open(row.name, row.roster_id, row.id, true)
      },
      {
        label: t("manager.teaching.makeup"),
        icon: Timer,
        type: "primary",
        link: true,
        hidden: ({ row }) => props.result || !BUTTONS.value.grantMakeup || row.status === 2 || row.status === 6,
        onClick: ({ row }) => open(row as ExamCandidate)
      }
    ]
  }
]);
/** 查询指定考试的考生与成绩。 */
async function requestCandidatesTable(params: PageCandidatesRequest) {
  if (!id.value) return { data: { list: [], total: 0 } };
  const result = await defExamCandidateService.PageCandidates({
    ...buildPageRequest(params),
    name: params.name ?? "",
    id: id.value
  });
  return { data: { list: result.items, total: Number(result.total) } };
}

/** 查看当前测验的班级学情。 */
function openReport() {
  if (exam.value) void router.push({ name: "ReportClass", query: reportTaskQuery(exam.value) });
}

/** 清空上一名考生的补考数据。 */
function open(row: ExamCandidate) {
  selected.value = row;
  period.value = [];
  extra.value = 1;
  reason.value = "";
  visible.value = true;
}
/** 仅为当前选中的考生追加补考机会。 */
async function grant() {
  if (submitting.value) return;
  const row = selected.value;
  if (!row || !period.value?.length || !reason.value.trim() || !extra.value) {
    ElMessage.warning(t("manager.teaching.invalid"));
    return;
  }
  submitting.value = true;
  try {
    await defExamCandidateService.GrantMakeup({
      id: row.id,
      revision: row.revision,
      extra_attempts: extra.value,
      makeup_start: period.value[0].toISOString(),
      makeup_end: period.value[1].toISOString(),
      reason: reason.value,
      request_id: requestId()
    });
    visible.value = false;
    ElMessage.success(t("manager.teaching.saved"));
    await table.value?.getTableList();
  } finally {
    submitting.value = false;
  }
}
</script>
