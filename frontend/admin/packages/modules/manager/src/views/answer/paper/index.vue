<template>
  <div class="paper-box">
    <el-card shadow="never">
      <template #header
        ><div class="bar">
          <b>{{ t("manager.teaching.register") }}</b><el-button
            v-if="BUTTONS.recordPaperBatch"
            :icon="Check"
            type="primary"
            :disabled="!rows.some(r => r.receipt && !r.done)"
            :loading="busy"
            @click="submit"
            >{{ t("manager.teaching.validate") }}</el-button
          >
        </div></template
      >
      <el-space wrap>
        <el-segmented
          v-model="exam"
          :options="[
            { label: t('manager.teaching.homework'), value: false },
            { label: t('manager.teaching.exam'), value: true }
          ]"
        />
        <el-select v-model="id" filterable style="width: 250px" :placeholder="t('manager.teaching.task')"
          ><el-option v-for="v in choices" :key="v.id" :value="v.id" :label="v.title"
        /></el-select>
        <el-tag v-if="!exam && missing" :type="overdue ? 'danger' : 'info'">
          {{ t(overdue ? "manager.report.overdue" : "manager.report.missing") }}
        </el-tag>
        <el-tag type="warning">{{ t("manager.teaching.missingHint") }}</el-tag>
        <el-button :icon="Check" @click="receiveAll">{{ t("manager.teaching.allReceived") }}</el-button>
      </el-space>
      <el-table v-loading="loading" :data="rows" border>
        <el-table-column prop="no" :label="t('manager.teaching.no')" width="96" />
        <el-table-column prop="name" :label="t('manager.teaching.student')" min-width="105" />
        <el-table-column :label="t('manager.teaching.receipt')" width="138"
          ><template #default="{ row }"
            ><el-select v-model="row.receipt" clearable :disabled="row.done"
              ><el-option :label="t('manager.teaching.received')" :value="2" /><el-option
                :label="t('manager.teaching.missing')"
                :value="1" /></el-select></template
        ></el-table-column>
        <el-table-column :label="t('manager.teaching.total')" width="145"
          ><template #default="{ row }"
            ><el-input-number
              v-model="row.total"
              :min="0"
              :max="maximum / 100"
              :precision="2"
              :controls="false"
              style="width: 120px"
              :disabled="row.receipt !== 2 || row.done || row.correction" /></template
        ></el-table-column>
        <el-table-column :label="t('manager.teaching.details')" min-width="135"
          ><template #default="{ row }"
            ><el-button
              :icon="EditPen"
              link
              type="primary"
              :disabled="row.receipt !== 2 || row.done || row.correction"
              @click="active = row as RecordRow"
              >{{ t("manager.teaching.mark") }} · {{ Object.keys(row.marks).length }}</el-button
            ></template
          ></el-table-column
        >
        <el-table-column :label="t('manager.teaching.comment')" min-width="175"
          ><template #default="{ row }"
            ><el-input
              v-model="row.comment"
              :disabled="row.receipt !== 2 || row.done || row.correction"
              maxlength="4096" /></template
        ></el-table-column>
        <el-table-column prop="message" :label="t('manager.teaching.result')" min-width="146" />
      </el-table>
      <el-alert :closable="false" type="info" :title="t('manager.teaching.totalHint')" />
    </el-card>
    <el-dialog :model-value="!!active" :title="active?.name" @closed="active = undefined" @close="active = undefined">
      <template v-if="active">
        <div v-for="item in items" :key="item.seq" class="bar">
          <p>{{ item.seq }}. {{ item.stem }} ({{ points(item.max_score) }})</p>
          <el-radio-group v-model="active.marks[item.seq]"
            ><el-radio-button :value="1">{{ t("manager.teaching.right") }}</el-radio-button
            ><el-radio-button :value="2">{{ t("manager.teaching.wrong") }}</el-radio-button></el-radio-group
          >
          <el-button link :icon="Close" @click="delete active.marks[item.seq]">{{ t("manager.teaching.remove") }}</el-button>
        </div></template
      >
    </el-dialog>
  </div>
</template>
<script setup lang="ts">
import { defAnswerAttemptService } from "@manager/admin-module/api/manager/admin/v1/answer_attempt";
import { defExamPaperService } from "@manager/admin-module/api/manager/admin/v1/exam_paper";
import { defExamSessionService } from "@manager/admin-module/api/manager/admin/v1/exam_session";
import { defHomeworkRecipientService } from "@manager/admin-module/api/manager/admin/v1/homework_recipient";
import { defHomeworkTaskService } from "@manager/admin-module/api/manager/admin/v1/homework_task";
import { computed, ref, watch } from "vue";
import { Check, EditPen, Close } from "@element-plus/icons-vue";
import { t } from "@liujitcn/kratos-admin-core";
import { useAuthButtons } from "@liujitcn/kratos-admin-core/auth";
import { confirmAction, handleConfirmDismissal } from "@liujitcn/kratos-admin-core/utils";
import type { TeachingQuestion } from "@manager/admin-module/rpc/manager/admin/v1/homework_task";
import type { PaperRecord } from "@manager/admin-module/rpc/manager/admin/v1/answer_attempt";
import { dateText, loadPages, options, points, requestId, useTasks } from "../../homework/common";
import { selectionId } from "../../selection";
defineOptions({ name: "AnswerPaper", inheritAttrs: false });
/** 学生待提交的单行纸质结果，保留服务器逐人反馈。 */
interface RecordRow {
  id: string;
  no: string;
  name: string;
  round: number;
  revision: number;
  receipt?: 1 | 2;
  total?: number;
  comment: string;
  marks: Record<number, 1 | 2>;
  message: string;
  done: boolean;
  correction: boolean;
  key: string;
}
const { BUTTONS } = useAuthButtons();
const route = useRoute();
const entrySession = selectionId(route.query.session_id);
const entryHomework = selectionId(route.query.homework_id ?? route.query.id);
const exam = ref(!!entrySession);
const homework = useTasks(false);
const sessions = useTasks(true);
const overdue = route.query.overdue === "1";
const missing = overdue || route.query.status === "3";
const choices = computed(() =>
  exam.value
    ? sessions.tasks.value.filter(e => "mode" in e && e.mode === 1)
    : homework.tasks.value.filter(h => h.status === 2 && (!overdue || ("due_at" in h && Date.parse(h.due_at) < Date.now())))
);
const id = ref("");
const loading = ref(false);
const busy = ref(false);
const rows = ref<RecordRow[]>([]);
const items = ref<TeachingQuestion[]>([]);
const active = ref<RecordRow>();
const maximum = computed(() => items.value.reduce((sum, q) => sum + q.max_score, 0));
watch(choices, list => {
  const entryId = exam.value ? entrySession : entryHomework;
  if (!list.some(x => x.id === id.value)) id.value = list.find(task => task.id === entryId)?.id ?? list[0]?.id ?? "";
  else void load();
});
watch([id, exam], load, { immediate: true });
/** 加载可登记的任务及当前轮次，已收内容不可覆盖。 */
async function load() {
  const target = id.value;
  rows.value = [];
  items.value = [];
  if (!target || !choices.value.some(x => x.id === target)) return;
  loading.value = true;
  try {
    const common = { comment: "", done: false, message: "" };
    if (exam.value) {
      const session = await defExamSessionService.GetExam({ id: target });
      if (!session.exam || target !== id.value) return;
      items.value = (await defExamPaperService.GetPaper({ id: session.exam.paper_id })).items;
      rows.value = session.candidates
        .filter(x => x.status !== 6 && x.used_attempts < (session.exam?.max_attempts ?? 0) + x.extra_attempts)
        .map(x => ({
          ...common,
          id: x.id,
          no: x.student_no,
          name: x.name,
          round: x.used_attempts + 1,
          revision: x.revision,
          correction: false,
          marks: {},
          key: requestId()
        }));
    } else {
      const [info, recipients] = await Promise.all([
        defHomeworkTaskService.GetHomework({ id: target }),
        loadPages(page_num =>
          defHomeworkRecipientService.PageRecipients({
            id: target,
            name: "",
            status: missing ? undefined : Number(route.query.status) || undefined,
            page_size: 100,
            page_num
          })
        )
      ]);
      if (target !== id.value) return;
      items.value = info.items;
      rows.value = recipients
        // 工作台把未交和被退回待重交合计，待订正另外统计。
        .filter(x => x.status === 3 || x.status === 4 || (!missing && x.status === 5))
        .map(x => ({
          ...common,
          id: x.id,
          no: x.student_no,
          name: x.name,
          round: x.round_no,
          revision: x.revision,
          correction: x.status === 5,
          marks: {},
          key: requestId()
        }));
    }
  } finally {
    loading.value = false;
  }
}
/** 快速将未处理的行标记为已收。 */
function receiveAll() {
  for (const row of rows.value) if (!row.done && !row.receipt) row.receipt = 2;
}
/** 本地逐项核对分数和题序，提交后保留冲突行。 */
async function submit() {
  if (busy.value) return;
  const selected = rows.value.filter(row => row.receipt && !row.done);
  const batch: PaperRecord[] = [];
  for (const row of selected) {
    const received = row.receipt === 2;
    const results = received
      ? items.value
          .filter(i => row.marks[i.seq])
          .map(i => ({ seq: i.seq, verdict: row.marks[i.seq], score: row.marks[i.seq] === 1 ? i.max_score : 0, feedback: "" }))
      : [];
    const total = received && row.total !== undefined ? Math.round(row.total * 100) : undefined;
    const sum = results.reduce((n, v) => n + v.score, 0);
    const possible = items.value.filter(i => !row.marks[i.seq]).reduce((n, v) => n + v.max_score, 0);
    if (
      received &&
      ((total === undefined && (results.length > 0 || row.comment) && results.length < items.value.length) ||
        (total !== undefined && (total < sum || total > sum + possible)))
    ) {
      ElMessage.warning(row.name + " · " + t("manager.teaching.invalidScore"));
      return;
    }
    batch.push({
      task: {
        target: exam.value
          ? { $case: "exam_candidate_id", exam_candidate_id: row.id }
          : { $case: "homework_recipient_id", homework_recipient_id: row.id }
      },
      round_no: row.round,
      revision: row.revision,
      receipt: row.receipt!,
      total_score: total,
      item_results: results,
      comment: received ? row.comment : "",
      request_id: row.key
    });
  }
  busy.value = true;
  try {
    const confirmed = await confirmAction(t("manager.teaching.batchCount", { count: batch.length }), {
      title: t("manager.teaching.validate")
    }).catch(handleConfirmDismissal);
    if (!confirmed) return;
    const result = await defAnswerAttemptService.RecordPaperBatch({ items: batch });
    for (const item of result.items) {
      const row = selected.find(r => r.key === item.request_id);
      if (!row) continue;
      row.done = item.success;
      row.message = item.success
        ? t("manager.teaching.saved")
        : [item.reason, options("channel")[item.channel - 1]?.label, item.submitted_at ? dateText(item.submitted_at) : ""]
            .filter(Boolean)
            .join(" · ");
    }
  } finally {
    busy.value = false;
  }
}
</script>
<style scoped lang="scss">
.paper-box {
  overflow: auto;
  height: 100%;
}
.bar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
}
.el-table,
.el-alert {
  margin-top: 16px;
}
</style>
