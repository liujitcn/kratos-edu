<template>
  <div class="editor">
    <el-alert
      v-if="followup"
      class="followup"
      type="info"
      show-icon
      :closable="false"
      :title="
        t(
          followup.target_kind === ReportTargetKind.REPORT_TARGET_KIND_HOMEWORK
            ? 'manager.teaching.followupHomework'
            : 'manager.teaching.followupExam',
          {
            id: followup.target_id,
            seq: followup.seq
          }
        )
      "
      :description="t('manager.teaching.followupConstraint')"
    />
    <el-alert
      v-else-if="invalidFollowup"
      class="followup"
      type="error"
      show-icon
      :closable="false"
      :title="t('manager.teaching.followupInvalid')"
    />
    <el-form label-width="auto" :disabled="busy" @submit.prevent>
      <el-row :gutter="14">
        <el-col :xs="24" :lg="15">
          <el-card shadow="never">
            <template #header
              ><div class="heading">
                <b>{{
                  t(paper ? "manager.teaching.compose" : followup ? "manager.teaching.followup" : "manager.teaching.assign")
                }}</b><el-tag>{{ t("manager.teaching.total") }} {{ points(total) }}</el-tag>
              </div></template
            >
            <el-form-item :label="t('manager.teaching.title')" required
              ><el-input v-model="form.title" maxlength="128" show-word-limit
            /></el-form-item>
            <el-form-item v-if="!paper" :label="t('manager.teaching.room')" required
              ><el-select v-model="form.classroom_id" :disabled="!!followup" filterable @change="changeRoom"
                ><el-option v-for="v in classes" :key="v.value" v-bind="v" /></el-select
            ></el-form-item>
            <el-form-item v-else :label="t('manager.teaching.grade')" required
              ><el-select v-model="grade" @change="clearItems"
                ><el-option v-for="v in grades" :key="v.value" v-bind="v" /></el-select
            ></el-form-item>
            <el-form-item :label="t('manager.teaching.subject')" required
              ><el-select v-model="form.subject_id" :disabled="!!followup" @change="clearItems"
                ><el-option v-for="v in available" :key="v.value" v-bind="v" /></el-select
            ></el-form-item>
            <el-form-item v-if="!paper" :label="t('manager.teaching.instructions')"
              ><el-input v-model="form.instructions" type="textarea" :rows="3" maxlength="4096"
            /></el-form-item>
            <div class="heading">
              <b>{{ t("manager.teaching.items") }} · {{ items.length }}</b
              ><el-button :icon="Plus" type="primary" link :disabled="!ready" @click="choose">{{
                t("manager.teaching.add")
              }}</el-button>
            </div>
            <el-table :data="items" border
              ><el-table-column type="index" width="55" />
              <el-table-column prop="stem" :label="t('manager.teaching.stem')" min-width="158" />
              <el-table-column :label="t('manager.teaching.points')" width="124"
                ><template #default="{ row }"
                  ><el-input-number
                    :model-value="row.max_score / 100"
                    :precision="2"
                    :controls="false"
                    :min="0.01"
                    :max="10000"
                    style="width: 96px"
                    @change="row.max_score = Math.round(($event ?? 0) * 100)" /></template
              ></el-table-column>
              <el-table-column :label="t('common.field.operation')" width="132"
                ><template #default="{ $index }">
                  <el-button
                    :icon="Top"
                    link
                    :disabled="!$index"
                    :aria-label="t('manager.teaching.up')"
                    @click="swap($index, -1)"
                  />
                  <el-button
                    :icon="Bottom"
                    link
                    :disabled="$index === items.length - 1"
                    :aria-label="t('manager.teaching.down')"
                    @click="swap($index, 1)"
                  />
                  <el-button
                    :icon="Delete"
                    link
                    type="danger"
                    :aria-label="t('manager.teaching.remove')"
                    @click="items.splice($index, 1)"
                  /> </template></el-table-column
            ></el-table>
          </el-card>
        </el-col>
        <el-col :xs="24" :lg="9">
          <el-card shadow="never">
            <template #header
              ><b>{{ paper ? t("manager.teaching.structure") : t("manager.teaching.settings") }}</b></template
            >
            <template v-if="paper">
              <el-descriptions :column="1" border>
                <el-descriptions-item v-for="k in options('kind')" :key="k.value" :label="k.label">{{
                  items.filter(i => i.kind === k.value).length
                }}</el-descriptions-item>
              </el-descriptions>
              <el-alert v-if="duplicate" :closable="false" type="warning" :title="t('manager.teaching.duplicate')" />
            </template>
            <template v-else>
              <el-form-item :label="t('manager.teaching.due')" required
                ><el-date-picker v-model="form.due_at" type="datetime" value-format="YYYY-MM-DDTHH:mm:ssZ" style="width: 100%"
              /></el-form-item>
              <el-form-item :label="t('manager.teaching.minutes')"
                ><el-input-number v-model="form.estimated_minutes" :min="1" :max="1440" :precision="0"
              /></el-form-item>
              <el-form-item
                ><el-checkbox v-model="form.allow_late">{{ t("manager.teaching.late") }}</el-checkbox
                ><el-checkbox v-model="form.require_correction">{{ t("manager.teaching.require") }}</el-checkbox></el-form-item
              >
              <PublishRoster
                ref="roster"
                v-model="rosterIds"
                :initial="selectionId(route.query.roster_id)"
                :classroom="form.classroom_id"
              />
            </template>
          </el-card>
        </el-col>
      </el-row>
      <el-card shadow="never" class="bar">
        <el-button :icon="View" :disabled="!items.length" @click="preview = true">{{ t("manager.teaching.preview") }}</el-button>
        <el-button
          v-if="paper ? BUTTONS.savePaper : BUTTONS.saveHomework"
          :icon="DocumentChecked"
          :disabled="invalidFollowup"
          :loading="busy"
          @click="save(false)"
          >{{ t("manager.teaching.saveDraft") }}</el-button
        >
        <el-button
          v-if="!paper && BUTTONS.publishHomework && BUTTONS.saveHomework"
          type="primary"
          :icon="Promotion"
          :disabled="invalidFollowup"
          :loading="busy"
          @click="save(true)"
          >{{ t("manager.teaching.publish") }}</el-button
        >
      </el-card>
    </el-form>
    <el-dialog v-model="picker" width="min(880px,94%)" :title="t('manager.teaching.add')" destroy-on-close>
      <el-alert
        v-if="followup"
        class="followup"
        type="info"
        show-icon
        :closable="false"
        :title="t('manager.teaching.followupConstraint')"
      />
      <el-space wrap>
        <el-segmented
          v-model="rule"
          :options="[
            { label: t('manager.teaching.bank'), value: false },
            { label: t('manager.teaching.rule'), value: true }
          ]"
          @change="search(1)"
        />
        <el-input v-if="!rule" v-model="keyword" clearable :placeholder="t('manager.teaching.stem')" @keyup.enter="search(1)" />
        <el-select
          v-model="point"
          clearable
          filterable
          :placeholder="t('manager.teaching.point')"
          style="width: 175px"
          @change="search(1)"
          ><el-option v-for="p in pointOptions" :key="p.id" :value="p.id" :label="p.name"
        /></el-select>
        <el-button :icon="Search" @click="search(1)">{{ t("manager.teaching.search") }}</el-button>
      </el-space>
      <el-table v-loading="loading" :data="choices" border>
        <el-table-column prop="stem" :label="t('manager.teaching.stem')" />
        <el-table-column width="122" :label="t('manager.teaching.kind')"
          ><template #default="{ row }">{{ options("kind")[row.kind - 1]?.label }}</template></el-table-column
        >
        <el-table-column width="130" :label="t('manager.teaching.quantity')"
          ><template #default="{ row }"
            ><el-input-number
              v-if="row.rule_id"
              v-model="row.count"
              style="width: 106px"
              :min="1"
              :max="200"
              :precision="0"
            /><span v-else>1</span></template
          ></el-table-column
        >
        <el-table-column width="92" :label="t('common.field.operation')"
          ><template #default="{ row }"
            ><el-button type="primary" :icon="Plus" link @click="append(row as Choice)">{{
              t("manager.teaching.addOne")
            }}</el-button></template
          ></el-table-column
        >
      </el-table>
      <el-pagination
        v-model:current-page="page"
        :page-size="10"
        :total="choiceTotal"
        layout="total,prev,pager,next"
        @current-change="search"
      />
      <template #footer
        ><el-button type="primary" @click="picker = false"
          >{{ t("manager.teaching.items") }} · {{ items.length }}</el-button
        ></template
      >
    </el-dialog>
    <el-dialog v-model="preview" :title="form.title"
      ><p>{{ form.instructions }}</p>
      <p v-for="(item, i) in items" :key="i">{{ i + 1 }}. {{ item.stem }} ({{ points(item.max_score) }})</p></el-dialog
    >
    <PrintSheet ref="print" />
  </div>
</template>
<script setup lang="ts">
import { defExamPaperService } from "@manager/admin-module/api/manager/admin/v1/exam_paper";
import { defHomeworkTaskService } from "@manager/admin-module/api/manager/admin/v1/homework_task";
import { defQuestionItemService } from "@manager/admin-module/api/manager/admin/v1/question_item";
import { defQuestionRuleService } from "@manager/admin-module/api/manager/admin/v1/question_rule";
import { Plus, Top, Bottom, Delete, View, DocumentChecked, Promotion, Search } from "@element-plus/icons-vue";
import { ref, reactive, computed, onMounted, watch } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import { useAuthButtons } from "@liujitcn/kratos-admin-core/auth";
import { confirmAction, handleConfirmDismissal } from "@liujitcn/kratos-admin-core/utils";
import type { HomeworkFollowupSource, TeachingItemInput } from "@manager/admin-module/rpc/manager/admin/v1/homework_task";
import { ReportTargetKind } from "@manager/admin-module/rpc/manager/common/v1/report_enum";
import { options, points, requestId, useTeaching } from "../common";
import { selectionId } from "../../selection";
import PublishRoster from "./PublishRoster.vue";
import PrintSheet from "./PrintSheet.vue";
const props = defineProps<{ paper?: boolean }>();
/** 编辑时保留题干和题型，提交时仅保留来源与分值。 */
type Choice = TeachingItemInput & { stem: string; kind: number; count?: number };
const { BUTTONS } = useAuthButtons();
const route = useRoute();
const router = useRouter();
const { classes, rooms, catalog, subjects, grades, ready: catalogReady } = useTeaching();
const roster = ref<InstanceType<typeof PublishRoster>>();
const print = ref<InstanceType<typeof PrintSheet>>();
const id = ref<string>();
const revision = ref<number>();
const grade = ref("");
const followup = ref<HomeworkFollowupSource>();
const invalidFollowup = ref(false);
const form = reactive({
  title: "",
  subject_id: "",
  classroom_id: "",
  instructions: "",
  due_at: "",
  allow_late: false,
  require_correction: false,
  estimated_minutes: undefined as number | undefined
});
const room = computed(() => rooms.value.find(r => r.id === form.classroom_id));
const available = computed(() =>
  props.paper ? subjects.value : subjects.value.filter(s => room.value?.subject_ids.includes(s.value))
);
const pointOptions = computed(() => catalog.value?.points.filter(item => item.subject_id === form.subject_id) ?? []);
const ready = computed(() => !invalidFollowup.value && form.subject_id && (props.paper ? grade.value : room.value?.grade_id));
const items = ref<Choice[]>([]);
const total = computed(() => items.value.reduce((sum, item) => sum + item.max_score, 0));
const duplicate = computed(() =>
  items.value.some(
    (item, i) => item.question_version_id && items.value.findIndex(x => x.question_version_id === item.question_version_id) !== i
  )
);
const rosterIds = ref<string[]>([]);
const choices = ref<Choice[]>([]);
const picker = ref(false);
const preview = ref(false);
const keyword = ref("");
const point = ref<string>();
const rule = ref(false);
const page = ref(1);
const choiceTotal = ref(0);
const loading = ref(false);
const busy = ref(false);
const original = selectionId(route.query.id);
if (!original) {
  watch(
    catalogReady,
    () => {
      const linkedRoom = selectionId(route.query.classroom_id);
      const linkedSubject = selectionId(route.query.subject_id);
      form.classroom_id = rooms.value.find(item => item.id === linkedRoom)?.id ?? "";
      form.subject_id = available.value.find(item => item.value === linkedSubject)?.value ?? "";
      if (
        !props.paper &&
        [route.query.followup_kind, route.query.followup_id, route.query.followup_seq].some(v => v !== undefined)
      ) {
        const target_kind = Number(route.query.followup_kind);
        const target_id = selectionId(route.query.followup_id);
        const seq = Number(route.query.followup_seq);
        if (
          (target_kind !== ReportTargetKind.REPORT_TARGET_KIND_HOMEWORK &&
            target_kind !== ReportTargetKind.REPORT_TARGET_KIND_EXAM) ||
          !target_id ||
          !Number.isInteger(seq) ||
          seq < 1 ||
          !form.classroom_id ||
          !form.subject_id
        ) {
          invalidFollowup.value = true;
          return;
        }
        followup.value = { target_kind, target_id, seq };
        point.value = pointOptions.value.find(item => item.id === selectionId(route.query.followup_point))?.id;
      }
    },
    { once: true }
  );
}
onMounted(async () => {
  if (!original) return;
  if (props.paper) {
    const result = await defExamPaperService.GetPaper({ id: original });
    if (!result.paper) return;
    const p = result.paper;
    form.subject_id = p.subject_id;
    form.title = p.title;
    grade.value = p.grade_id;
    if (!route.query.copy && p.status === 1) {
      id.value = p.id;
      revision.value = p.revision;
    }
    items.value = result.items;
  } else {
    const result = await defHomeworkTaskService.GetHomework({ id: original });
    const h = result.homework;
    if (!h || h.status !== 1) return;
    id.value = h.id;
    revision.value = h.revision;
    followup.value = h.followup_source;
    for (const key of Object.keys(form) as (keyof typeof form)[]) Object.assign(form, { [key]: h[key] });
    items.value = result.items;
  }
});
/** 学科或年级变化后清除不再适用的题目。 */
function clearItems() {
  items.value = [];
  point.value = undefined;
}
/** 切换班级时回填唯一任教学科。 */
function changeRoom() {
  form.subject_id = available.value.length === 1 ? available.value[0].value : "";
  clearItems();
}
/** 局部调整题序。 */
function swap(index: number, delta: number) {
  const row = items.value.splice(index, 1)[0];
  items.value.splice(index + delta, 0, row);
}
/** 打开指定年级与学科下的选题窗口。 */
async function choose() {
  picker.value = true;
  await search(1);
}
/** 分页查询已审核版本或启用的出题规则。 */
async function search(n: number) {
  page.value = n;
  loading.value = true;
  try {
    const params = {
      subject_id: form.subject_id,
      grade_id: props.paper ? grade.value : room.value?.grade_id,
      point_id: point.value || undefined,
      page_num: n,
      page_size: 10
    };
    if (rule.value) {
      const result = await defQuestionRuleService.PageQuestionRules({ ...params, enabled: true });
      choices.value = result.items.map(i => ({ stem: i.name, kind: i.kind, rule_id: i.id, max_score: 100, count: 1 }));
      choiceTotal.value = Number(result.total);
    } else {
      const result = await defQuestionItemService.PageQuestions({
        ...params,
        keyword: keyword.value,
        status: 2,
        version_status: 3
      });
      choices.value = result.items.map(i => ({
        stem: i.stem,
        kind: i.kind,
        question_version_id: i.current_version_id,
        max_score: 100
      }));
      choiceTotal.value = Number(result.total);
    }
  } finally {
    loading.value = false;
  }
}
/** 动态规则可重复使用，固定题重复添加时提示。 */
function append(item: Choice) {
  const count = item.count ?? 1;
  if (items.value.length + count > 200) {
    ElMessage.warning(t("manager.teaching.limit"));
    return;
  }
  if (item.question_version_id && items.value.some(x => x.question_version_id === item.question_version_id)) {
    ElMessage.warning(t("manager.teaching.duplicate"));
    return;
  }
  for (let i = 0; i < count; i++) items.value.push({ ...item });
}
/** 校验题单后保存草稿，发布失败仍保留可继续编辑的版本。 */
async function save(publish: boolean) {
  if (busy.value) return;
  if (
    !ready.value ||
    !form.title.trim() ||
    !items.value.length ||
    items.value.some(item => !item.max_score) ||
    (!props.paper && !form.due_at) ||
    duplicate.value
  ) {
    ElMessage.warning(t("manager.teaching.invalid"));
    return;
  }
  busy.value = true;
  try {
    if (publish) {
      if (!roster.value?.count) {
        ElMessage.warning(t("manager.teaching.chooseStudents"));
        return;
      }
      const confirmed = await confirmAction(
        t("manager.teaching.confirmPublish", { title: form.title, count: roster.value.count }),
        { title: t("manager.teaching.publish") }
      ).catch(handleConfirmDismissal);
      if (!confirmed) return;
    }
    const payload = {
      id: id.value,
      revision: revision.value,
      title: form.title,
      subject_id: form.subject_id,
      items: items.value.map(({ question_version_id, rule_id, max_score }) => ({ question_version_id, rule_id, max_score })),
      request_id: requestId()
    };
    if (props.paper) {
      const result = await defExamPaperService.SavePaper({ ...payload, grade_id: grade.value });
      if (result.paper) {
        id.value = result.paper.id;
        revision.value = result.paper.revision;
        items.value = result.items;
      }
      if (result.warnings.length) ElMessage.warning(result.warnings.join(" · "));
    } else {
      const result = await defHomeworkTaskService.SaveHomework({
        ...form,
        ...payload,
        followup_source: followup.value,
        due_at: new Date(form.due_at).toISOString()
      });
      id.value = result.id;
      revision.value = result.revision;
      if (publish) {
        const published = await defHomeworkTaskService.PublishHomework({
          id: result.id,
          revision: result.revision,
          roster_ids: rosterIds.value,
          request_id: requestId()
        });
        ElMessage.success(
          t("manager.teaching.publishedStats", {
            count: published.count,
            notified: published.notify_count,
            offline: published.offline_count
          })
        );
        await router.replace({ name: "HomeworkDetail", query: { id: result.id } });
        return;
      }
    }
    ElMessage.success(t("manager.teaching.saved"));
    if (props.paper && id.value && BUTTONS.value.printPaper) await print.value?.open(id.value, true);
  } finally {
    busy.value = false;
  }
}
</script>
<style scoped lang="scss">
.editor {
  height: 100%;
  overflow: auto;
}
.heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  min-height: 28px;
}
.el-card {
  height: 100%;
}
.followup {
  margin: 0 0 12px;
}
.bar {
  height: auto;
  margin-top: 14px;
  text-align: right;
}
.el-table,
.el-alert,
.el-pagination {
  margin-top: 12px;
}
</style>
