<template>
  <div class="table-box">
    <ProTable ref="table" row-key="id" :columns="columns" :header-actions="actions" :request-api="requestExamsTable" />
    <ProDialog
      v-model="visible"
      width="min(760px,94%)"
      :title="t('manager.teaching.session')"
      :confirm-text="t('manager.teaching.saveDraft')"
      :confirm-loading="busy"
      destroy-on-close
      @confirm="save(false)"
    >
      <el-form v-if="visible" label-width="auto" :disabled="busy">
        <el-form-item :label="t('manager.teaching.title')" required
          ><el-input v-model="form.title" maxlength="128"
        /></el-form-item>
        <el-form-item :label="t('manager.teaching.room')" required
          ><el-select v-model="form.classroom_id" filterable @change="form.paper_id = ''"
            ><el-option v-for="r in classes" :key="r.value" v-bind="r" /></el-select
        ></el-form-item>
        <el-form-item :label="t('manager.teaching.paper')" required
          ><el-select v-model="form.paper_id" filterable
            ><el-option v-for="p in available" :key="p.id" :label="p.title" :value="p.id" /></el-select
        ></el-form-item>
        <el-form-item :label="t('manager.teaching.mode')"
          ><el-radio-group v-model="form.mode"><el-radio v-for="o in options('mode')" :key="o.value" v-bind="o" /></el-radio-group
        ></el-form-item>
        <el-form-item :label="t('manager.teaching.window')" required
          ><el-date-picker v-model="period" type="datetimerange" style="width: 100%"
        /></el-form-item>
        <el-form-item :label="t('manager.teaching.duration')"
          ><el-input-number v-model="minutes" :min="1" :max="1440" :precision="0"
        /></el-form-item>
        <el-form-item :label="t('manager.teaching.attempts')"
          ><el-input-number v-model="form.max_attempts" :min="1" :max="100" :precision="0"
        /></el-form-item>
        <PublishRoster ref="roster" v-model="rosterIds" :classroom="form.classroom_id" />
      </el-form>
      <template v-if="BUTTONS.publishExam" #footer>
        <el-button :icon="DocumentChecked" :loading="busy" @click="save(false)">{{ t("manager.teaching.saveDraft") }}</el-button>
        <el-button :icon="Promotion" type="primary" :loading="busy" @click="save(true)">{{
          t("manager.teaching.publish")
        }}</el-button>
      </template>
    </ProDialog>
  </div>
</template>
<script setup lang="ts">
import { defExamPaperService } from "@manager/admin-module/api/manager/admin/v1/exam_paper";
import { defExamSessionService } from "@manager/admin-module/api/manager/admin/v1/exam_session";
import { ref, computed } from "vue";
import { DocumentChecked, Promotion, EditPen, User, View, CirclePlus } from "@element-plus/icons-vue";
import { t } from "@liujitcn/kratos-admin-core";
import { useAuthButtons } from "@liujitcn/kratos-admin-core/auth";
import { confirmAction, handleConfirmDismissal } from "@liujitcn/kratos-admin-core/utils";
import ProDialog from "@liujitcn/kratos-admin-core/components/Dialog/ProDialog.vue";
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import type { ColumnProps, HeaderActionProps, ProTableInstance } from "@liujitcn/kratos-admin-core/components/ProTable/interface";
import { buildPageRequest } from "@liujitcn/kratos-admin-core/table";
import type { PageExamsRequest, ExamSession, SaveExamRequest } from "@manager/admin-module/rpc/manager/admin/v1/exam_session";
import type { ExamPaper } from "@manager/admin-module/rpc/manager/admin/v1/exam_paper";
import { loadPages, options, requestId, useTeaching } from "../../homework/common";
import PublishRoster from "../../homework/components/PublishRoster.vue";
defineOptions({ name: "ExamSession", inheritAttrs: false });
const { BUTTONS } = useAuthButtons();
const router = useRouter();
const { classes, rooms, subjects } = useTeaching();
const table = ref<ProTableInstance>();
const visible = ref(false);
const busy = ref(false);
const form = ref<SaveExamRequest>({
  title: "",
  classroom_id: "",
  paper_id: "",
  starts_at: "",
  ends_at: "",
  duration_seconds: 3600,
  max_attempts: 1,
  mode: 1,
  request_id: ""
});
const period = ref<Date[]>([]);
const minutes = ref(60);
const rosterIds = ref<string[]>([]);
const roster = ref<InstanceType<typeof PublishRoster>>();
const papers = ref<ExamPaper[]>([]);
const available = computed(() => {
  const room = rooms.value.find(r => r.id === form.value.classroom_id);
  return papers.value.filter(p => p.grade_id === room?.grade_id && room.subject_ids.includes(p.subject_id));
});
const actions = computed<HeaderActionProps[]>(() => [
  {
    label: t("manager.teaching.newSession"),
    icon: CirclePlus,
    type: "primary",
    hidden: () => !BUTTONS.value.saveExam,
    onClick: () => open()
  }
]);
const columns = computed<ColumnProps[]>(() => [
  { prop: "title", label: t("manager.teaching.session"), minWidth: 145 },
  { prop: "classroom_id", label: t("manager.teaching.room"), minWidth: 105, enum: classes.value, search: { el: "select" } },
  { prop: "subject_id", label: t("manager.teaching.subject"), minWidth: 90, enum: subjects.value, search: { el: "select" } },
  { prop: "mode", label: t("manager.teaching.mode"), minWidth: 94, enum: options("mode"), search: { el: "select" } },
  {
    prop: "starts_at",
    label: t("manager.teaching.starts"),
    cellType: "datetime",
    minWidth: 165,
    search: { el: "date-picker", key: "date", props: { type: "date", valueFormat: "YYYY-MM-DD" } }
  },
  { prop: "ends_at", label: t("manager.teaching.ends"), cellType: "datetime", minWidth: 165 },
  { prop: "candidate_count", label: t("manager.teaching.count"), minWidth: 75 },
  { prop: "status", label: t("common.field.status"), enum: options("exam"), tag: true, minWidth: 95, search: { el: "select" } },
  {
    prop: "operation",
    label: t("common.field.operation"),
    cellType: "actions",
    minWidth: 195,
    actions: [
      {
        label: t("common.action.edit"),
        icon: EditPen,
        link: true,
        type: "primary",
        hidden: ({ row }) => row.status !== 1 || !BUTTONS.value.saveExam,
        onClick: ({ row }) => open(row as ExamSession)
      },
      {
        label: t("manager.teaching.candidates"),
        icon: User,
        link: true,
        type: "primary",
        hidden: ({ row }) => row.status === 1,
        onClick: ({ row }) => {
          void router.push({ name: "ExamCandidates", query: { id: row.id } });
        }
      },
      {
        label: t("manager.teaching.score"),
        icon: View,
        link: true,
        type: "primary",
        hidden: ({ row }) => row.status === 1,
        onClick: ({ row }) => {
          void router.push({ name: "ExamResult", query: { id: row.id } });
        }
      }
    ]
  }
]);
/** 查询考试场次。 */
async function requestExamsTable(params: PageExamsRequest) {
  const result = await defExamSessionService.PageExams(buildPageRequest(params));
  return { data: { list: result.items, total: Number(result.total) } };
}
/** 每次打开均回填当前场次并刷新可选试卷。 */
async function open(e?: ExamSession) {
  papers.value = await loadPages(page_num => defExamPaperService.PagePapers({ page_num, page_size: 100 }));
  form.value = {
    id: e?.id,
    revision: e?.revision,
    title: e?.title ?? "",
    classroom_id: e?.classroom_id ?? "",
    paper_id: e?.paper_id ?? "",
    mode: e?.mode ?? 1,
    starts_at: "",
    ends_at: "",
    max_attempts: e?.max_attempts ?? 1,
    duration_seconds: 0,
    request_id: ""
  };
  period.value = e ? [new Date(e.starts_at), new Date(e.ends_at)] : [];
  minutes.value = e ? Math.ceil(e.duration_seconds / 60) : 60;
  rosterIds.value = [];
  visible.value = true;
}
/** 保存考试，确认后锁定试卷和考生名单。 */
async function save(publish: boolean) {
  if (busy.value) return;
  const f = form.value;
  if (
    !f.title.trim() ||
    !f.classroom_id ||
    !f.paper_id ||
    !period.value?.length ||
    period.value[0] >= period.value[1] ||
    !minutes.value ||
    !f.max_attempts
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
      const confirmed = await confirmAction(t("manager.teaching.confirmPublish", { title: f.title, count: roster.value.count }), {
        title: t("manager.teaching.publish")
      }).catch(handleConfirmDismissal);
      if (!confirmed) return;
    }
    const result = await defExamSessionService.SaveExam({
      ...f,
      starts_at: period.value[0].toISOString(),
      ends_at: period.value[1].toISOString(),
      duration_seconds: minutes.value * 60,
      request_id: requestId()
    });
    f.id = result.id;
    f.revision = result.revision;
    if (publish) {
      const published = await defExamSessionService.PublishExam({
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
    } else ElMessage.success(t("manager.teaching.saved"));
    visible.value = false;
    await table.value?.getTableList();
  } finally {
    busy.value = false;
  }
}
</script>
