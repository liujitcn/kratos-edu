<template>
  <ProDialog
    v-model="visible"
    width="min(1120px,96%)"
    :title="sheet?.attempt?.title"
    :show-footer="!readonly"
    :confirm-text="sheet?.attempt?.grading_version ? t('manager.teaching.regrade') : t('manager.teaching.confirmGrade')"
    :confirm-loading="busy"
    destroy-on-close
    append-to-body
    @confirm="submit"
    @closed="sheet = undefined"
  >
    <template v-if="sheet?.attempt">
      <el-descriptions :column="3" border
        ><el-descriptions-item :label="t('manager.teaching.student')">{{ sheet.attempt.name }}</el-descriptions-item
        ><el-descriptions-item :label="t('manager.teaching.round')">{{ sheet.attempt.round_no }}</el-descriptions-item
        ><el-descriptions-item :label="t('manager.teaching.submittedAt')">{{
          dateText(sheet.attempt.submitted_at)
        }}</el-descriptions-item></el-descriptions
      >
      <el-row :gutter="16">
        <el-col :xs="24" :md="15">
          <el-space wrap
            ><el-image
              v-for="(a, i) in sheet.attachments"
              :key="a.file_id"
              :src="a.url"
              :initial-index="i"
              :preview-src-list="sheet.attachments.map(x => x.url)"
              preview-teleported
              fit="contain"
              style="width: 150px; height: 135px"
          /></el-space>
          <el-card v-for="item in sheet.items" :key="item.question?.seq" shadow="never">
            <template v-if="item.question">
              <p>{{ item.question.material }}</p>
              <b>{{ item.question.seq }}. {{ item.question.stem }} ({{ points(item.question.max_score) }})</b>
              <p v-for="o in item.question.options" :key="o.id">{{ o.id }}. {{ o.content }}</p>
              <p>{{ t("manager.teaching.response") }} · {{ item.response.join(" / ") || "—" }}</p>
              <p>{{ t("manager.teaching.key") }} · {{ item.question.answer_key.join(" / ") }} {{ item.question.rubric }}</p>
              <el-space wrap>
                <el-radio-group
                  :disabled="readonly"
                  :model-value="item.result?.verdict"
                  @change="mark(item as GradingQuestion, Number($event))"
                  ><el-radio-button v-for="v in options('verdict').slice(0, 3)" :key="v.value" :value="v.value">{{
                    v.label
                  }}</el-radio-button></el-radio-group
                >
                <el-input-number
                  v-if="item.result"
                  :model-value="(item.result.score ?? 0) / 100"
                  :disabled="readonly || item.result.verdict !== 3"
                  :min="0"
                  :max="item.question.max_score / 100"
                  :precision="2"
                  @change="item.result.score = Math.round(($event ?? 0) * 100)"
                />
                <el-button v-if="!readonly && item.result" link :icon="Close" @click="item.result = undefined">{{
                  t("manager.teaching.remove")
                }}</el-button>
              </el-space>
              <el-input
                v-if="item.result"
                v-model="item.result.feedback"
                :placeholder="t('manager.teaching.comment')"
                :disabled="readonly"
                maxlength="4096"
              />
            </template>
          </el-card>
        </el-col>
        <el-col :xs="24" :md="9">
          <el-card shadow="never">
            <el-form label-position="top" :disabled="readonly || busy">
              <el-form-item :label="t('manager.teaching.total')"
                ><el-input-number
                  v-model="total"
                  :precision="2"
                  :min="0"
                  :max="maxTotal / 100"
                  :placeholder="points(calculated)"
                /><el-button v-if="complete" link type="primary" @click="total = calculated / 100">{{
                  t("manager.teaching.sum")
                }}</el-button></el-form-item
              >
              <el-form-item :label="t('manager.teaching.comment')"
                ><el-input v-model="comment" type="textarea" :rows="4" maxlength="4096"
              /></el-form-item>
              <el-form-item v-if="sheet.attempt.grading_version && !readonly" :label="t('manager.teaching.change')" required
                ><el-input v-model="reason" type="textarea" maxlength="255"
              /></el-form-item>
              <el-button
                v-if="BUTTONS.suggestGrading && !readonly && !sheet.attempt.grading_version"
                :icon="MagicStick"
                :loading="busy"
                @click="suggest"
                >{{ t("manager.teaching.suggest") }}</el-button
              >
              <template v-if="suggestion"
                ><el-alert :title="suggestion.comment" :closable="false" />
                <p v-if="suggestion.review_seqs.length">
                  {{ t("manager.teaching.reviewItems") }} {{ suggestion.review_seqs.join(", ") }}
                </p>
                <p v-for="item in suggestion.items" :key="item.seq">
                  {{ item.seq }}. {{ points(item.score) }} · {{ item.feedback }}
                </p>
                <el-button :icon="Check" @click="accept">{{ t("manager.teaching.accept") }}</el-button></template
              >
            </el-form>
          </el-card>
          <el-card v-if="sheet.history.length" shadow="never">
            <template #header>{{ t("manager.teaching.history") }}</template>
            <section v-for="history in sheet.history" :key="history.version_no">
              <b>V{{ history.version_no }} · {{ points(history.total_score) }}</b>
              <p>{{ dateText(history.graded_at) }} · {{ t("manager.teaching.grader") }} {{ history.grader_id }}</p>
              <p>{{ history.change_reason }} {{ history.comment }}</p>
              <p v-for="row in history.item_results" :key="row.seq">
                {{ row.seq }}. {{ options("verdict")[row.verdict - 1]?.label }} · {{ points(row.score) }} {{ row.feedback }}
              </p>
            </section>
          </el-card>
        </el-col>
      </el-row>
    </template>
  </ProDialog>
</template>
<script setup lang="ts">
import { defAnswerAttemptService } from "@manager/admin-module/api/manager/admin/v1/answer_attempt";
import { defAnswerGradingService } from "@manager/admin-module/api/manager/admin/v1/answer_grading";
import { ref, computed } from "vue";
import { MagicStick, Check, Close } from "@element-plus/icons-vue";
import { t } from "@liujitcn/kratos-admin-core";
import { useAuthButtons } from "@liujitcn/kratos-admin-core/auth";
import ProDialog from "@liujitcn/kratos-admin-core/components/Dialog/ProDialog.vue";
import { confirmAction, handleConfirmDismissal } from "@liujitcn/kratos-admin-core/utils";
import type { GetGradingSheetResponse, GradingQuestion } from "@manager/admin-module/rpc/manager/admin/v1/answer_attempt";
import type { SuggestGradingResponse } from "@manager/admin-module/rpc/manager/admin/v1/answer_grading";
import { dateText, options, points, requestId } from "../../homework/common";
const emit = defineEmits<{ saved: [] }>();
const { BUTTONS } = useAuthButtons();
const sheet = ref<GetGradingSheetResponse>();
const suggestion = ref<SuggestGradingResponse>();
const visible = ref(false);
const readonly = ref(true);
const busy = ref(false);
const total = ref<number>();
const reason = ref("");
const comment = ref("");
const maxTotal = computed(() => sheet.value?.items.reduce((sum, q) => sum + (q.question?.max_score ?? 0), 0) ?? 0);
const calculated = computed(() => sheet.value?.items.reduce((sum, q) => sum + (q.result?.score ?? 0), 0) ?? 0);
const complete = computed(() => sheet.value?.items.every(q => !!q.result));
/** 授权读取原始答卷，清理上次评审内容。 */
async function open(id: string, view: boolean) {
  sheet.value = await defAnswerAttemptService.GetGradingSheet({ id });
  readonly.value = view;
  reason.value = "";
  suggestion.value = undefined;
  const score = sheet.value.attempt?.total_score;
  total.value = score === undefined ? undefined : score / 100;
  comment.value = sheet.value.history[0]?.comment ?? "";
  visible.value = true;
}
/** 正误自动给出满分或零分，部分正确由老师填写分数。 */
function mark(item: GradingQuestion, verdict: number) {
  if (!item.question) return;
  item.result = {
    seq: item.question.seq,
    verdict,
    score: verdict === 1 ? item.question.max_score : 0,
    feedback: item.result?.feedback ?? ""
  };
}
/** 只请求建议，不改动正式评分。 */
async function suggest() {
  if (!sheet.value?.attempt) return;
  busy.value = true;
  try {
    suggestion.value = await defAnswerGradingService.SuggestGrading({ id: sheet.value.attempt.id });
  } finally {
    busy.value = false;
  }
}
/** 采纳建议填入待确认表单。 */
function accept() {
  if (!suggestion.value || !sheet.value) return;
  comment.value = suggestion.value.comment;
  for (const result of suggestion.value.items) {
    const item = sheet.value.items.find(q => q.question?.seq === result.seq);
    if (item) item.result = { ...result };
  }
  suggestion.value = undefined;
}
/** 按当前版本执行终判或追加改判，保留冲突表单。 */
async function submit() {
  const attempt = sheet.value?.attempt;
  if (busy.value || readonly.value || !attempt || !sheet.value) return;
  if (
    (attempt.grading_version && !reason.value.trim()) ||
    (!complete.value && total.value === undefined) ||
    (complete.value && total.value !== undefined && Math.round(total.value * 100) !== calculated.value)
  ) {
    ElMessage.warning(t("manager.teaching.invalidScore"));
    return;
  }
  const req = {
    id: attempt.id,
    expected_grading_version: attempt.grading_version,
    comment: comment.value,
    item_results: sheet.value.items.flatMap(i => (i.result ? [i.result] : [])),
    total_score: total.value === undefined ? undefined : Math.round(total.value * 100),
    request_id: requestId()
  };
  busy.value = true;
  try {
    const confirmed = await confirmAction(attempt.title + " · " + attempt.name, {
      title: t("manager.teaching.confirmGrade")
    }).catch(handleConfirmDismissal);
    if (!confirmed) return;
    if (attempt.grading_version) await defAnswerGradingService.RegradeAttempt({ ...req, change_reason: reason.value });
    else await defAnswerGradingService.GradeAttempt(req);
    visible.value = false;
    ElMessage.success(t("manager.teaching.saved"));
    emit("saved");
  } finally {
    busy.value = false;
  }
}
defineExpose({ open });
</script>
<style scoped lang="scss">
.el-card,
.el-input,
.el-row,
.el-alert {
  margin-top: 12px;
}
p {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
