<template>
  <div class="report-page">
    <el-skeleton v-if="!ready" :rows="5" animated />
    <template v-else>
      <el-card class="admin-page-card scope-card">
        <div class="report-scope">
          <el-space wrap>
            <ClassroomCampusSelect v-model="campusScope" :campuses="campuses" style="width: 175px" />
            <el-select
              v-model="roomId"
              filterable
              :disabled="!rooms.length"
              :aria-label="t('manager.report.room')"
              style="width: 170px"
            >
              <el-option v-for="entry in rooms" :key="entry.id" :value="entry.id" :label="entry.name" />
            </el-select>
            <el-tag v-if="room">{{ room.role === 1 ? t("manager.report.owner") : t("manager.report.teacher") }}</el-tag>
            <el-tag v-if="room?.is_head_teacher" type="success">{{ t("manager.report.head") }}</el-tag>
            <el-tag v-if="available.length === 1 && !overview" type="info">{{ subjectText(available) }}</el-tag>
            <el-select
              v-else
              v-model="subject"
              :disabled="!room"
              :aria-label="t('manager.report.subject')"
              :placeholder="t(overview ? 'manager.report.all' : 'common.placeholder.select')"
              style="width: 142px"
              @change="changeSubject"
            >
              <el-option v-if="overview" value="" :label="t('manager.report.all')" />
              <el-option v-for="id in available" :key="id" :value="id" :label="subjectText([id])" />
            </el-select>
            <el-select
              v-if="mode === 'learner'"
              v-model="learner"
              filterable
              :disabled="!room"
              :aria-label="t('manager.report.learner')"
              style="width: 175px"
              @change="load()"
            >
              <el-option
                v-for="item in learners"
                :key="item.roster_id"
                :value="item.roster_id"
                :label="item.roster_no + ' · ' + item.display_name"
              />
            </el-select>
            <el-date-picker
              v-if="mode !== 'desk'"
              v-model="dates"
              type="daterange"
              :disabled="!room"
              :clearable="false"
              value-format="YYYY-MM-DD"
              :start-placeholder="t('manager.report.start')"
              :end-placeholder="t('manager.report.end')"
              @change="changeSubject"
            />
            <el-select
              v-if="mode !== 'desk'"
              v-model="target"
              clearable
              filterable
              :disabled="!room"
              :placeholder="t('manager.report.tasks')"
              style="width: 180px"
              @change="load()"
            >
              <el-option
                v-for="task in taskOptions"
                :key="task.target_kind + ':' + task.target_id"
                :value="task.target_kind + ':' + task.target_id"
                :label="task.title"
              />
            </el-select>
            <el-button :icon="Refresh" :loading="loading" @click="refreshClass">{{ t("manager.report.refresh") }}</el-button>
          </el-space>
          <el-space wrap>
            <el-button
              v-if="mode === 'desk' && room && router.hasRoute('ReportClass')"
              :icon="DataAnalysis"
              @click="go('ReportClass', { subject_id: room.is_head_teacher ? '' : subject })"
              >{{ t("manager.report.report") }}</el-button
            >
            <el-button
              v-if="mode === 'desk' && canTeach && router.hasRoute('AnswerPaper')"
              :icon="Document"
              @click="go('AnswerPaper')"
              >{{ t("manager.report.collect") }}</el-button
            >
            <el-tag v-if="!canTeach && subject" type="info">{{ t("manager.report.readOnly") }}</el-tag>
            <el-button v-if="canAssignHomework" type="primary" :icon="CirclePlus" @click="go('HomeworkEdit')">
              {{ mode === "desk" ? t("manager.report.assign") : t("manager.report.retrain") }}
            </el-button>
            <WeeklyReport
              v-if="mode === 'class' && room && overview && !subject && !target && report && !loading"
              :key="room.id"
              :room-id="room.id"
              :room-name="room.name"
            />
            <el-button
              v-if="mode === 'class' && BUTTONS.exportClassReport"
              :icon="Download"
              :disabled="!report || loading"
              :loading="exporting"
              @click="exportCsv"
            >
              {{ t("manager.report.export") }}
            </el-button>
          </el-space>
        </div>
      </el-card>
      <el-skeleton v-if="loading" :rows="8" animated />
      <el-empty
        v-else-if="failed || (room && !report)"
        :description="t(failed ? 'manager.report.failed' : 'manager.report.empty')"
      />
      <template v-else>
        <ReportRates
          v-if="mode !== 'desk'"
          :metrics="report?.metrics"
          :colors="chartTheme.palette"
          :remainder-color="chartTheme.divider"
        />
        <section class="report-metrics">
          <el-card
            v-for="metric in metrics"
            :key="metric.label"
            :class="['admin-page-card', { 'is-link': metric.route && router.hasRoute(metric.route) }]"
            @click="metric.route && router.hasRoute(metric.route) && go(metric.route, metric.query)"
          >
            <div class="report-heading">
              <el-text>{{ metric.label }}</el-text>
              <el-tag class="metric-icon" :type="metric.tone || 'primary'" disable-transitions>
                <el-icon size="18"><component :is="metric.icon" /></el-icon>
              </el-tag>
            </div>
            <div class="report-heading metric-bottom">
              <strong class="report-value">{{ metric.value }}</strong>
              <template v-if="metric.route && router.hasRoute(metric.route)">
                <el-button v-if="metric.related" link @click.stop="go(metric.route, metric.related.query)">
                  {{ metric.related.label }} {{ metric.related.count }} ›
                </el-button>
                <el-button
                  link
                  type="primary"
                  :aria-label="t('manager.report.view') + metric.label"
                  @click.stop="go(metric.route, metric.query)"
                >
                  {{ t("manager.report.view") }} ›
                </el-button>
              </template>
            </div>
          </el-card>
        </section>
        <el-alert
          v-if="mode !== 'desk' && report?.narrative"
          type="info"
          :closable="false"
          show-icon
          :title="t('manager.report.advice')"
          :description="narrative"
        />
        <section class="report-charts report-trend">
          <el-card class="admin-page-card">
            <template #header>
              <div class="report-heading">
                <el-space wrap>
                  <strong>{{ t(mode === "desk" ? "manager.report.week" : "manager.report.trend") }}</strong>
                  <el-date-picker
                    v-if="mode === 'desk'"
                    :model-value="dates[1]"
                    type="date"
                    size="small"
                    style="width: 134px"
                    :clearable="false"
                    :disabled="!room"
                    :aria-label="t('manager.report.end')"
                    value-format="YYYY-MM-DD"
                    @update:model-value="changeWeek"
                  />
                </el-space>
                <el-radio-group v-model="measure" size="small">
                  <el-radio-button v-if="mode !== 'desk'" value="score">{{ t("manager.report.examTrend") }}</el-radio-button>
                  <el-radio-button value="completion">{{ t("manager.report.completion") }}</el-radio-button>
                  <el-radio-button value="accuracy">{{ t("manager.report.accuracy") }}</el-radio-button>
                </el-radio-group>
              </div>
            </template>
            <ECharts v-if="chart.series.length" :option="chart" height="210" />
            <el-empty v-else :image-size="92" :description="t('manager.report.empty')" />
            <el-space v-if="overview && !subject && measure === 'score'" wrap>
              <el-button
                v-for="[id, row] in latestScores"
                :key="id"
                size="small"
                :disabled="!available.includes(id)"
                @click="selectReportSubject(id)"
                >{{ subjectText([id]) }} · {{ points(row.score) }} ›</el-button
              >
            </el-space>
          </el-card>
          <el-card class="admin-page-card">
            <template #header
              ><strong>{{ t("manager.report.frequent") }}</strong></template
            >
            <el-empty v-if="!errors.length" :image-size="92" :description="t('manager.report.empty')" />
            <div
              v-for="(item, index) in errors"
              :key="[item.target_kind, item.target_id, item.seq].join('-')"
              class="report-rank"
            >
              <el-tag>{{ index + 1 }}</el-tag>
              <div class="report-rank-item report-error">
                <el-button link type="primary" :disabled="!canViewTask(item)" @click="focusTask(item)">{{ item.stem }}</el-button>
                <el-progress
                  :percentage="percentage(item.incorrect_count, item.sample_count)"
                  :show-text="false"
                  :stroke-width="6"
                />
              </div>
              <div class="report-error-meta">
                <el-text>{{ item.incorrect_count }} / {{ item.sample_count }}</el-text>
                <el-button
                  v-if="mode !== 'desk' && canAssignHomework && item.point_ids.length"
                  link
                  type="primary"
                  size="small"
                  @click="assignFollowup(item)"
                >
                  {{ t("manager.teaching.followup") }}
                </el-button>
              </div>
            </div>
          </el-card>
        </section>
        <section v-if="mode !== 'desk'" class="report-charts">
          <el-card class="admin-page-card">
            <template #header
              ><strong>{{ t("manager.report.mastery") }}</strong></template
            >
            <el-table :data="report?.points ?? []" :empty-text="t('manager.report.empty')">
              <el-table-column prop="name" :label="t('manager.report.point')" min-width="115" />
              <el-table-column prop="sample_count" :label="t('manager.report.sample')" min-width="85" />
              <el-table-column :label="t('manager.report.accuracy')" min-width="140">
                <template #default="{ row }">
                  <el-progress v-if="row.rate_bp !== undefined" :percentage="row.rate_bp / 100" />
                  <el-text v-else>{{ t("manager.report.empty") }}</el-text>
                </template>
              </el-table-column>
            </el-table>
          </el-card>
          <el-card class="admin-page-card">
            <template #header
              ><strong>{{ t("manager.report.distribution") }}</strong></template
            >
            <el-empty v-if="!graded" :description="t('manager.report.empty')" />
            <template v-else>
              <ReportDonut :values="bands" :colors="chartTheme.palette" :summary="graded" :caption="t('manager.report.graded')" />
              <div v-for="(band, index) in bands" :key="band.name" class="report-rank">
                <span class="report-dot" :style="{ backgroundColor: chartTheme.palette[index % chartTheme.palette.length] }" />
                <el-text>{{ band.name }}</el-text>
                <el-text class="report-rank-item">{{ band.value }}</el-text>
                <el-text>{{ percentage(band.value, graded) }}%</el-text>
              </div>
            </template>
          </el-card>
        </section>
        <el-card v-if="mode !== 'desk'" class="admin-page-card">
          <template #header>
            <div class="report-heading">
              <strong>{{ t("manager.report.workload") }}</strong>
              <el-text v-if="report?.workload" tag="small">
                {{ report.workload.start_date }} – {{ report.workload.end_date }}
              </el-text>
            </div>
          </template>
          <el-empty v-if="!workloads.length" :image-size="92" :description="t('manager.report.empty')" />
          <div v-else class="report-workload">
            <ReportDonut
              v-if="workloadTotal > 0"
              :values="workloadSlices"
              :colors="chartTheme.palette"
              :summary="formatMinutes(workloadTotal)"
              :caption="t('manager.report.minutesPerDay')"
            />
            <div>
              <el-text tag="small">{{ t("manager.report.workloadBasis") }}</el-text>
              <div v-for="(row, index) in workloads" :key="row.subject_id" class="report-rank">
                <span class="report-dot" :style="{ backgroundColor: chartTheme.palette[index % chartTheme.palette.length] }" />
                <el-button
                  v-if="overview && !subject && available.includes(row.subject_id)"
                  type="primary"
                  link
                  @click="selectReportSubject(row.subject_id)"
                  >{{ subjectText([row.subject_id]) }}</el-button
                >
                <el-text v-else>{{ subjectText([row.subject_id]) }}</el-text>
                <el-text class="report-rank-item">{{ row.estimated_count ?? 0 }} / {{ row.task_count }}</el-text>
                <el-text>{{
                  row.daily_minutes == null ? "—" : formatMinutes(row.daily_minutes) + " " + t("manager.report.minutesPerDay")
                }}</el-text>
              </div>
            </div>
          </div>
        </el-card>
        <el-card v-if="mode !== 'desk'" class="admin-page-card">
          <template #header
            ><strong>{{ t("manager.report.attention") }}</strong></template
          >
          <el-text tag="small">{{ t("manager.report.attentionBasis") }}</el-text>
          <el-table :data="attention" :empty-text="t('manager.report.empty')">
            <el-table-column :label="t('manager.report.learner')" min-width="130">
              <template #default="{ row }">
                <el-button
                  v-if="mode === 'class' && router.hasRoute('ReportLearner')"
                  type="primary"
                  link
                  @click="go('ReportLearner', { roster_id: row.rosterId, subject_id: row.subjectId })"
                  >{{ row.name }}</el-button
                >
                <el-text v-else>{{ row.name }}</el-text>
              </template>
            </el-table-column>
            <el-table-column prop="subjectName" :label="t('manager.report.subject')" min-width="110" />
            <el-table-column prop="scores" :label="t('manager.report.scoreDecline')" min-width="180" />
          </el-table>
        </el-card>
        <el-card v-if="mode === 'class'" class="admin-page-card">
          <template #header
            ><strong>{{ t("manager.report.students") }}</strong></template
          >
          <el-table :data="report?.learners ?? []" :empty-text="t('manager.report.empty')" max-height="380">
            <el-table-column prop="roster_no" :label="t('manager.report.no')" min-width="90" />
            <el-table-column prop="display_name" :label="t('manager.report.learner')" min-width="120">
              <template #default="{ row }"
                ><el-button link type="primary" @click="go('ReportLearner', { roster_id: row.roster_id })">{{
                  row.display_name
                }}</el-button></template
              >
            </el-table-column>
            <el-table-column prop="missing_count" :label="t('manager.report.missing')" sortable min-width="108" />
            <el-table-column prop="metrics.sample_count" :label="t('manager.report.sample')" min-width="99" />
            <el-table-column prop="metrics.rate_bp" :label="t('manager.report.accuracy')" sortable min-width="126">
              <template #default="{ row }">{{ rate(row.metrics?.rate_bp) }}</template>
            </el-table-column>
            <el-table-column prop="metrics.correction_count" :label="t('manager.report.corrections')" min-width="95" />
            <el-table-column prop="metrics.similar_count" :label="t('manager.report.similar')" min-width="108" />
          </el-table>
        </el-card>
        <el-card class="admin-page-card">
          <template #header
            ><strong>{{ t("manager.report.recent") }}</strong></template
          >
          <el-table :data="tasks" :empty-text="t('manager.report.empty')" max-height="420">
            <el-table-column prop="title" :label="t('manager.report.task')" min-width="175" />
            <el-table-column prop="subject_id" :label="t('manager.report.subject')" min-width="92">
              <template #default="{ row }">{{ subjectText([row.subject_id]) }}</template>
            </el-table-column>
            <el-table-column prop="due_at" :label="t('manager.report.due')" min-width="175" sortable>
              <template #default="{ row }">{{ dateText(row.due_at) }}</template>
            </el-table-column>
            <el-table-column :label="t('manager.report.submitted')" min-width="145">
              <template #default="{ row }"
                ><el-progress
                  :percentage="percentage(row.submitted_count, row.assigned_count)"
                  :format="() => row.submitted_count + ' / ' + row.assigned_count"
              /></template>
            </el-table-column>
            <el-table-column prop="graded_count" :label="t('manager.report.graded')" min-width="80" />
            <el-table-column prop="average_score" :label="t('manager.report.average')" min-width="90">
              <template #default="{ row }">{{ points(row.average_score) }}</template>
            </el-table-column>
            <el-table-column :label="t('common.field.operation')" min-width="170">
              <template #default="{ row }">
                <el-button
                  v-if="canViewTask(row as TaskSummary)"
                  type="primary"
                  link
                  :icon="View"
                  @click="focusTask(row as TaskSummary)"
                  >{{ t("manager.report.view") }}</el-button
                >
                <el-button
                  v-if="room?.subject_ids.includes(row.subject_id) && router.hasRoute('AnswerGrading')"
                  type="primary"
                  link
                  :icon="EditPen"
                  @click="grade(row as TaskSummary)"
                  >{{ t("manager.report.grading") }}</el-button
                >
              </template>
            </el-table-column>
          </el-table>
        </el-card>
      </template>
    </template>
  </div>
</template>

<script setup lang="ts">
import { defClassroomInfoService } from "@manager/admin-module/api/manager/admin/v1/classroom_info";
import { defReportClassSummaryService } from "@manager/admin-module/api/manager/admin/v1/report_class_summary";
import { defReportMasteryService } from "@manager/admin-module/api/manager/admin/v1/report_mastery";
import { computed, onActivated, onBeforeUnmount, onMounted, ref, watch, type Component } from "vue";
import dayjs from "dayjs";
import { CirclePlus, Refresh, DataAnalysis, Document, Download, View, EditPen, Collection, Medal } from "@element-plus/icons-vue";
import { t } from "@liujitcn/kratos-admin-core";
import { useAuthButtons } from "@liujitcn/kratos-admin-core/auth";
import ECharts from "@liujitcn/kratos-admin-core/components/ECharts/index.vue";
import type {
  ErrorSummary,
  GetClassReportRequest,
  GetClassReportResponse,
  GetTeachingDeskResponse,
  LearnerSummary,
  TaskSummary
} from "@manager/admin-module/rpc/manager/admin/v1/report_class_summary";
import { useClassroom, useClassroomCatalog } from "../../classroom/shared";
import ClassroomCampusSelect from "../../classroom/components/ClassroomCampusSelect.vue";
import { dateText, points } from "../../homework/common";
import { selectionId } from "../../selection";
import WeeklyReport from "./WeeklyReport.vue";
import ReportDonut from "./ReportDonut.vue";
import ReportRates from "./ReportRates.vue";
import { reportTimeline, trendWithGaps } from "./reportTimeline";

/** 待办或统计卡片，只有可执行的待办提供跳转。 */
interface Indicator {
  label: string;
  value: string | number;
  icon: Component;
  tone?: "primary" | "success" | "warning" | "danger" | "info";
  route?: string;
  query?: Record<string, string>;
  related?: { label: string; count: number; query: Record<string, string> };
}

const props = defineProps<{ mode: "desk" | "class" | "learner" }>();
const { BUTTONS } = useAuthButtons();
const entryQuery = useRoute().query;
const router = useRouter();
const { room, roomId, rooms, campuses, campusScope, ready, manager, reload } = useClassroom();
const { subjectText } = useClassroomCatalog();
const overview = computed(() => props.mode !== "desk" && room.value?.is_head_teacher);
const subject = ref("");
const available = ref<string[]>([]);
const canTeach = computed(() => !failed.value && !!subject.value && room.value?.subject_ids?.includes(subject.value));
const dates = ref(defaultDates());
const learner = ref("");
const learners = ref<LearnerSummary[]>([]);
const taskOptions = ref<TaskSummary[]>([]);
const target = ref("");
const desk = ref<GetTeachingDeskResponse>();
const report = ref<GetClassReportResponse>();
// 按统计值生成当前语言的摘要，切换语言时无需重新加载班级或学生数据。
const narrative = computed(() => {
  const data = report.value;
  if (!data?.metrics) return data?.narrative;
  const { sample_count: total, correct_count: correct } = data.metrics;
  if (!total) return t("manager.report.noAttempts");
  const summary = t("manager.report.firstAttempts", { total, correct: correct ?? 0 });
  const first = data.points?.[0];
  return first && (first.rate_bp ?? 0) < 10000
    ? summary + " " + t("manager.report.reviewFirst", { point: first.name })
    : summary;
});
const loading = ref(false);
const failed = ref(false);
const exporting = ref(false);
/** 布置作业需要任教当前学科并具备保存权限。 */
const canAssignHomework = computed(
  () =>
    canTeach.value && BUTTONS.value.saveHomework && router.hasRoute("HomeworkEdit") && (props.mode !== "learner" || learner.value)
);
const measure = ref(props.mode === "desk" ? "completion" : "accuracy");
const chartTheme = ref({ primary: "", text: "", divider: "", palette: ["#039e8c", "#4375d1", "#ba7428", "#875ac0"] });
let revision = 0;
const tasks = computed(() => desk.value?.tasks ?? report.value?.tasks ?? []);
const errors = computed(() => (desk.value?.high_frequency ?? report.value?.high_frequency ?? []).slice(0, 5));
const bands = computed(() => (report.value?.distribution ?? []).map(item => ({ name: item.name, value: item.count ?? 0 })));
const graded = computed(() => bands.value.reduce((sum, item) => sum + item.value, 0));
const workloads = computed(() => report.value?.workload?.subjects ?? []);
const workloadSlices = computed(() =>
  workloads.value.map(row => ({ name: subjectText([row.subject_id]), value: row.daily_minutes ?? 0 }))
);
const workloadTotal = computed(() => workloadSlices.value.reduce((sum, row) => sum + row.value, 0));
const attention = computed(() =>
  (report.value?.learners ?? []).flatMap(row =>
    (row.declines ?? []).map(entry => ({
      rosterId: row.roster_id,
      name: row.display_name,
      subjectId: entry.subject_id,
      subjectName: subjectText([entry.subject_id]),
      scores: entry.scores.map(points).join(" → ")
    }))
  )
);
const latestScores = computed(() => {
  const latest = new Map<string, { date: string; score: number }>();
  for (const row of report.value?.trends ?? []) {
    const score = row.metrics?.total_score;
    if (score !== undefined && row.date >= (latest.get(row.subject_id)?.date ?? ""))
      latest.set(row.subject_id, { date: row.date, score });
  }
  return latest;
});
const metrics = computed<Indicator[]>(() => {
  const queue = desk.value;
  if (props.mode === "desk") {
    const items: Indicator[] = [
      {
        label: t("manager.report.missing"),
        value: queue?.missing_count ?? 0,
        icon: Timer,
        tone: "warning",
        route: room.value ? "AnswerPaper" : undefined,
        query: { status: "3" },
        related: { label: t("manager.report.overdue"), count: queue?.overdue_count ?? 0, query: { status: "3", overdue: "1" } }
      },
      {
        label: t("manager.report.grading"),
        value: queue?.grading_count ?? 0,
        icon: EditPen,
        tone: "info",
        route: room.value ? "AnswerGrading" : undefined,
        query: { status: "2" }
      },
      {
        label: t("manager.report.recheck"),
        value: queue?.check_count ?? 0,
        icon: View,
        tone: "success",
        route: room.value ? "HomeworkCorrection" : undefined,
        query: { status: "2" },
        related: { label: t("manager.report.correcting"), count: queue?.correction_count ?? 0, query: { status: "5" } }
      }
    ];
    if (manager.value)
      items.unshift({
        label: t("manager.report.pending"),
        value: queue?.pending_count ?? 0,
        icon: User,
        route: "ClassroomApplications"
      });
    return items;
  }
  const result = report.value?.metrics;
  const indicators: Indicator[] = [
    { label: t("manager.report.sample"), value: result?.sample_count ?? 0, icon: Document },
    { label: t("manager.report.corrections"), value: result?.correction_count ?? 0, icon: EditPen },
    { label: t("manager.report.similar"), value: result?.similar_count ?? 0, icon: Collection },
    { label: t("manager.report.total"), value: points(result?.total_score), icon: Medal }
  ];
  if (overview.value && !subject.value) {
    if (props.mode === "class") {
      indicators.unshift({
        label: t("manager.report.attention"),
        value: new Set(attention.value.map(row => row.rosterId)).size,
        icon: User,
        tone: "warning"
      });
    } else if (latestScores.value.size > 1) {
      const entries = [...latestScores.value];
      const high = Math.max(...entries.map(([, row]) => row.score));
      const low = Math.min(...entries.map(([, row]) => row.score));
      indicators.unshift({
        label: t("manager.report.subjectGap"),
        value: points(high - low),
        icon: DataAnalysis
      });
      if (high > low) {
        indicators.unshift(
          {
            label: t("manager.report.strongSubjects"),
            value: subjectText(entries.filter(([, row]) => row.score === high).map(([id]) => id)),
            icon: Medal
          },
          {
            label: t("manager.report.weakSubjects"),
            value: subjectText(entries.filter(([, row]) => row.score === low).map(([id]) => id)),
            icon: Collection
          }
        );
      }
    }
  }
  return indicators;
});

/** 跟随底座主题事件，保留已选班级、学科和时间范围。 */
function refreshChartTheme() {
  const style = getComputedStyle(document.documentElement);
  chartTheme.value = {
    primary: style.getPropertyValue("--el-color-primary").trim(),
    text: style.getPropertyValue("--el-text-color-secondary").trim(),
    divider: style.getPropertyValue("--el-border-color-lighter").trim(),
    palette: ["primary", "success", "warning", "danger", "info"].map(
      (color, index) =>
        style.getPropertyValue("--el-color-" + color).trim() || chartTheme.value.palette[index % chartTheme.value.palette.length]
    )
  };
}

onMounted(() => {
  refreshChartTheme();
  window.addEventListener("theme-change", refreshChartTheme);
});
onBeforeUnmount(() => window.removeEventListener("theme-change", refreshChartTheme));

const chart = computed(() => {
  const bySubject = new Map<string, Map<number, [number, number]>>();
  const { first, until, interval, bucket } = reportTimeline(dates.value[0], dates.value[1]);
  /** 同一时段的多个任务按每项实际分母合并。 */
  function add(id: string, date: string, count: number, total: number, grouped = false) {
    const day = bucket(date, grouped);
    if (!total || day === undefined) return;
    const row = bySubject.get(id) ?? new Map<number, [number, number]>();
    const [n, d] = row.get(day) ?? [0, 0];
    row.set(day, [n + count, d + total]);
    bySubject.set(id, row);
  }
  const score = measure.value === "score";
  const suffix = score ? "" : "%";
  if (score) {
    // 分科测验成绩在服务端已换算成百分制，零分有效，缺考和未评没有分值。
    for (const item of report.value?.trends ?? [])
      if (item.metrics?.total_score != null) add(item.subject_id, item.date, item.metrics.total_score, 10000, true);
  } else if (measure.value === "accuracy") {
    for (const item of report.value?.trends ?? [])
      if (item.metrics) add(item.subject_id, item.date, item.metrics.correct_count ?? 0, item.metrics.sample_count, true);
  } else {
    for (const task of report.value?.tasks ?? [])
      add(task.subject_id, task.due_at.slice(0, 10), task.submitted_count ?? 0, task.assigned_count);
  }
  const textStyle = { color: chartTheme.value.text };
  const single = bySubject.size === 1;
  return {
    useUTC: true,
    color: single ? [chartTheme.value.primary] : undefined,
    tooltip: {
      trigger: "axis" as const,
      valueFormatter: (value: unknown) => {
        const display = Array.isArray(value) ? value.at(-1) : value;
        return display == null ? "—" : display + suffix;
      }
    },
    legend: { show: !single, type: "scroll" as const, bottom: 0, textStyle },
    grid: { top: 16, left: 6, right: 24, bottom: single ? 6 : 38, containLabel: true },
    xAxis: {
      type: "time" as const,
      min: first === until ? first - interval / 2 : first,
      max: first === until ? until + interval / 2 : until,
      minInterval: interval,
      maxInterval: props.mode === "desk" ? interval : undefined,
      axisLabel: {
        ...textStyle,
        formatter: (day: number) => {
          const date = new Date(day).toISOString().slice(0, 10);
          return props.mode === "desk" ? date.slice(5).replace("-", "/") : date;
        }
      }
    },
    yAxis: {
      type: "value" as const,
      min: 0,
      max: 100,
      axisLabel: { ...textStyle, formatter: "{value}" + suffix },
      splitLine: { lineStyle: { color: chartTheme.value.divider } }
    },
    series: Array.from(bySubject, ([id, row]) => ({
      type: "line" as const,
      name: subjectText([id]),
      symbolSize: 7,
      areaStyle: single ? { opacity: 0.12 } : undefined,
      connectNulls: false,
      data: trendWithGaps(new Map([...row].map(([day, [count, total]]) => [day, percentage(count, total)])), interval)
    }))
  };
});

/** 班级改变或重新取权时清空旧数据，只恢复当前班级依然允许的筛选条件。 */
watch(room, async (current, previous) => {
  const version = ++revision;
  const sameClass = current?.id === previous?.id;
  const granted = current?.subject_ids ?? [];
  const previousGranted = previous?.subject_ids ?? [];
  const scopeUnchanged =
    sameClass &&
    current?.is_head_teacher === previous?.is_head_teacher &&
    granted.length === previousGranted.length &&
    granted.every(id => previousGranted.includes(id));
  const selected = entryQuery.classroom_id === current?.id ? entryQuery : {};
  const requested = sameClass ? subject.value : (selectionId(selected.subject_id) ?? "");
  const requestedLearner = sameClass ? learner.value : (selectionId(selected.roster_id) ?? "");
  const linkedTargetId = selectionId(selected.target_id);
  const linkTarget =
    linkedTargetId && (selected.target_kind === "1" || selected.target_kind === "2")
      ? selected.target_kind + ":" + linkedTargetId
      : "";
  const requestedTarget = sameClass ? (scopeUnchanged ? target.value : "") : linkTarget;
  report.value = desk.value = undefined;
  learners.value = [];
  taskOptions.value = [];
  available.value = [];
  subject.value = learner.value = target.value = "";
  failed.value = false;
  if (!current) {
    loading.value = false;
    return;
  }
  loading.value = true;
  try {
    let ids = granted;
    if (overview.value) {
      const details = await defClassroomInfoService.GetClassroomInfo({ id: current.id });
      if (version !== revision) return;
      ids = [...new Set([...ids, ...(details.teachers ?? []).flatMap(item => item.subject_ids ?? [])])];
    }
    available.value = ids;
    subject.value = ids.includes(requested) ? requested : overview.value ? "" : (ids[0] ?? "");
    const subjectAllowed = !requested || subject.value === requested;
    if (!scopeUnchanged || subject.value !== requested)
      measure.value = props.mode === "desk" ? "completion" : overview.value && !subject.value ? "score" : "accuracy";
    const selectedTarget = props.mode !== "desk" && subjectAllowed ? requestedTarget : "";
    if (entryQuery.start_date || entryQuery.end_date) {
      if (!sameClass) {
        const [start, end] = defaultDates();
        dates.value = subjectAllowed ? [String(selected.start_date || start), String(selected.end_date || end)] : [start, end];
      } else if (selectedTarget !== requestedTarget || (!scopeUnchanged && entryQuery.target_id)) {
        dates.value = defaultDates();
      }
    }
    await load(requestedLearner, selectedTarget);
  } catch {
    if (version === revision) {
      failed.value = true;
      loading.value = false;
    }
  }
});

/** 未指定统计日期时，工作台显示近七天，学情显示近六周。 */
function defaultDates() {
  const today = dayjs();
  return [today.subtract(props.mode === "desk" ? 6 : 41, "day").format("YYYY-MM-DD"), today.format("YYYY-MM-DD")];
}

/** 刷新班级权限，仍无班级时直接结束加载。 */
async function refreshClass() {
  const version = ++revision;
  loading.value = true;
  failed.value = false;
  report.value = desk.value = undefined;
  try {
    await reload();
  } catch {
    if (version === revision) failed.value = true;
  } finally {
    if (version === revision) loading.value = false;
  }
}

onActivated(() => {
  if (ready.value && !loading.value) void refreshClass();
});

/** 切换学科和日期后取消旧的任务限定，保留同班学生。 */
function changeSubject() {
  target.value = "";
  taskOptions.value = [];
  void load();
}

/** 分科下钻切换统计范围，同时保留班级、学生和日期。 */
function selectReportSubject(id: string) {
  subject.value = id;
  changeSubject();
}

/** 分科用时保留两位小数，提示被四舍五入为零的极小正数。 */
function formatMinutes(value: number) {
  return value > 0 && value < 0.005 ? "<0.01" : String(Number(value.toFixed(2)));
}

/** 截止日只影响趋势窗口，待办数始终反映当前状态。 */
function changeWeek(end: string) {
  dates.value = [dayjs(end).subtract(6, "day").format("YYYY-MM-DD"), end];
  void load();
}

/** 同步统计和导出的授权范围，未指定的可选字段从请求中省略。 */
function filters(selectedTarget = target.value): GetClassReportRequest {
  const [kind, id] = (selectedTarget || "").split(":");
  return {
    id: roomId.value,
    subject_id: subject.value || undefined,
    start_date: dates.value[0],
    end_date: dates.value[1],
    target_kind: kind ? Number(kind) : undefined,
    target_id: id || undefined
  };
}

/** 选定班级后加载报表，只展示最后一次选择的结果。 */
async function load(selectedLearner = learner.value, selectedTarget = target.value) {
  if (!room.value) return;
  const version = ++revision;
  loading.value = true;
  failed.value = false;
  report.value = desk.value = undefined;
  const request = filters(selectedTarget);
  try {
    if (!request.subject_id && !overview.value) return;
    const [summary, queue] = await Promise.all([
      defReportClassSummaryService.GetClassReport(request),
      props.mode === "desk"
        ? defReportClassSummaryService.GetTeachingDesk({ classroom_id: request.id, subject_id: request.subject_id })
        : undefined
    ]);
    if (version !== revision) return;
    if (
      request.target_id &&
      !summary.tasks.some(task => task.target_kind === request.target_kind && task.target_id === request.target_id)
    ) {
      taskOptions.value = [];
      target.value = "";
      learners.value = [];
      learner.value = "";
      return;
    }
    target.value = selectedTarget || "";
    if (!target.value || !taskOptions.value.length) taskOptions.value = summary.tasks;
    learners.value = summary.learners;
    if (props.mode === "learner") {
      learner.value =
        learners.value.find(item => item.roster_id === selectedLearner)?.roster_id ?? learners.value[0]?.roster_id ?? "";
      if (!learner.value) return;
      const result = await defReportMasteryService.GetLearnerReport({ ...request, id: learner.value });
      if (version === revision) report.value = result;
    } else {
      report.value = summary;
      desk.value = queue;
    }
  } catch {
    if (version === revision) failed.value = true;
  } finally {
    if (version === revision) loading.value = false;
  }
}

/** 由服务端重新授权并返回本次选定范围的 CSV 文件。 */
async function exportCsv() {
  const version = revision;
  exporting.value = true;
  try {
    const result = await defReportClassSummaryService.ExportClassReport(filters());
    if (version !== revision) return;
    const link = document.createElement("a");
    link.href = URL.createObjectURL(new Blob([result.content], { type: "text/csv;charset=utf-8" }));
    link.download = result.file_name;
    link.click();
    setTimeout(() => URL.revokeObjectURL(link.href), 1000);
  } finally {
    exporting.value = false;
  }
}

/** 所有快捷入口沿用当前班级、任教学科和名单范围。 */
function go(name: string, query: Record<string, string> = {}) {
  const scope: Record<string, string> = { classroom_id: roomId.value, subject_id: subject.value };
  if (props.mode === "learner" && learner.value) scope.roster_id = learner.value;
  if (name === "ReportLearner") {
    scope.start_date = dates.value[0];
    scope.end_date = dates.value[1];
    if (target.value) [scope.target_kind, scope.target_id] = target.value.split(":");
  }
  void router.push({ name, query: { ...scope, ...query } });
}

/** 单独授权工作台时，仅提供已装配的详情入口。 */
function canViewTask(item: TaskSummary | ErrorSummary) {
  return props.mode !== "desk" || router.hasRoute(item.target_kind === 1 ? "HomeworkDetail" : "ExamResult");
}

/** 班主任浏览非任教学科时始终停留在只读的统计范围内。 */
function focusTask(item: TaskSummary | ErrorSummary) {
  const task = tasks.value.find(x => x.target_kind === item.target_kind && x.target_id === item.target_id);
  const detail = item.target_kind === 1 ? "HomeworkDetail" : "ExamResult";
  if (task && room.value?.subject_ids.includes(task.subject_id) && router.hasRoute(detail)) {
    go(detail, { id: task.target_id, subject_id: task.subject_id });
  } else {
    target.value = item.target_kind + ":" + item.target_id;
    void load();
  }
}

/** 从任教学科的高频错题预填同类作业来源和选题知识点。 */
function assignFollowup(item: ErrorSummary) {
  go("HomeworkEdit", {
    followup_kind: String(item.target_kind),
    followup_id: item.target_id,
    followup_seq: String(item.seq),
    followup_point: item.point_ids[0]
  });
}

/** 任务类型决定批改队列使用的筛选字段。 */
function grade(task: TaskSummary) {
  go("AnswerGrading", {
    [task.target_kind === 1 ? "homework_id" : "session_id"]: task.target_id,
    subject_id: task.subject_id,
    status: "2"
  });
}

/** 进度和折线图统一保留两位小数。 */
function percentage(count: number, total: number) {
  return total ? Math.round((count * 10000) / total) / 100 : 0;
}

/** 缺少逐题成绩时没有正确率。 */
function rate(value?: number) {
  return value === undefined ? t("manager.report.empty") : String(value / 100) + "%";
}
</script>

<style scoped lang="scss">
.report-page {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 10px;
  min-width: 0;
}
.scope-card :deep(.el-card__body) {
  padding: 13px 18px;
}
.report-scope,
.report-heading,
.report-rank {
  display: flex;
  gap: 12px;
  align-items: center;
  justify-content: space-between;
}
.report-scope,
.report-heading {
  flex-wrap: wrap;
}
.report-metrics,
.report-charts {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 192px), 1fr));
  gap: 10px;
}
.report-charts {
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 380px), 1fr));
}
@media (min-width: 1200px) {
  .report-trend {
    grid-template-columns: minmax(0, 1.6fr) minmax(0, 1fr);
  }
}
.report-metrics :deep(.el-card__body) {
  padding: 16px 20px;
}
.metric-icon {
  width: 34px;
  height: 34px;
  border: 0;
}
.metric-bottom {
  margin-top: 12px;
  gap: 6px;
  .el-button {
    margin: 0;
    font-size: 12px;
  }
}
.is-link {
  cursor: pointer;
}
.report-value {
  margin-right: auto;
  font-size: 32px;
  line-height: 1.1;
  font-variant-numeric: tabular-nums;
  font-weight: 600;
  color: var(--el-text-color-primary);
}
.report-rank {
  min-height: 40px;
  & + & {
    margin-top: 3px;
  }
}
.report-rank-item {
  flex: 1;
  min-width: 0;
}
.report-dot {
  width: 10px;
  height: 10px;
  flex: 0 0 10px;
  border-radius: 50%;
}
.report-workload {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 220px), 1fr));
  align-items: center;
  gap: 12px;
}
.report-error {
  display: grid;
  grid-template-columns: minmax(0, 1.45fr) minmax(0, 1fr);
  align-items: center;
  gap: 10px;
  .el-button {
    max-width: 100%;
    justify-content: flex-start;
    height: auto;
    text-align: left;
    overflow-wrap: anywhere;
    white-space: normal;
  }
}
.report-error-meta {
  display: grid;
  flex-shrink: 0;
  gap: 4px;
  justify-items: end;
}
</style>
