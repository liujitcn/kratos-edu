<template>
  <div class="table-box">
    <ProTable ref="table" :key="id" row-key="id" :columns="columns" :request-api="requestRecipientsTable">
      <template #tableHeader>
        <el-space wrap>
          <el-select v-model="id" filterable style="width: 240px" :placeholder="t('manager.teaching.homework')"
            ><el-option v-for="h in tasks" :key="h.id" :label="h.title" :value="h.id"
          /></el-select>
          <template v-if="current">
            <el-button
              v-if="BUTTONS.remindRecipients && !correction"
              type="primary"
              :icon="Bell"
              :disabled="!table?.isSelected || current.status !== 2"
              @click="remind"
              >{{ t("manager.teaching.remind") }}</el-button
            >
            <template v-if="BUTTONS.printHomework && !correction">
              <el-button :icon="Printer" @click="print?.open(id, false)">{{ t("manager.teaching.blankSheet") }}</el-button>
              <el-button :icon="List" @click="print?.open(id, false, false, true)">{{ t("manager.teaching.roster") }}</el-button>
              <el-button :icon="Tickets" @click="print?.open(id, false, true)">{{ t("manager.teaching.key") }}</el-button>
            </template>
            <el-button v-if="BUTTONS.releaseHomework" :icon="Promotion" @click="release?.open(id, false)">{{
              t("manager.teaching.release")
            }}</el-button>
          </template>
        </el-space>
      </template>
    </ProTable>
    <PrintSheet ref="print" />
    <ReleaseDialog ref="release" @saved="refresh" />
    <GradingDialog ref="grading" @saved="table?.getTableList()" />
    <SchoolMode ref="mode" />
    <ProDialog
      v-model="visible"
      :title="selected?.name"
      width="min(720px,96%)"
      :show-footer="canCheck || canReturn"
      :confirm-loading="submitting"
      :confirm-text="selected?.status === 6 ? t('manager.teaching.correct') : t('manager.teaching.sendBack')"
      destroy-on-close
      @confirm="submit(false)"
    >
      <template v-if="selected">
        <p>{{ t("manager.teaching.round") }} {{ selected.round_no }} · {{ options("receipt")[selected.status - 1]?.label }}</p>
        <el-space wrap
          ><el-button v-for="(a, i) in selected.attempt_ids" :key="a" :icon="View" @click="grading?.open(a, true)"
            >{{ t("manager.teaching.attempt") }} {{ selected.attempt_ids.length - i }}</el-button
          ></el-space
        >
        <p>{{ selected.returned_reason }}</p>
        <template v-if="selected.status === 6">
          <el-checkbox-group v-model="seqs" :disabled="submitting"
            ><p v-for="item in items" :key="item.seq">
              <el-checkbox :value="item.seq">{{ item.seq }}. {{ item.stem }}</el-checkbox>
            </p></el-checkbox-group
          >
        </template>
        <el-input
          v-if="[1, 2, 6].includes(selected.status)"
          v-model="reason"
          :disabled="submitting"
          type="textarea"
          :placeholder="t('manager.teaching.reason')"
          maxlength="255"
          show-word-limit
        />
      </template>
      <template v-if="canCheck" #footer>
        <div class="dialog-footer">
          <el-button type="danger" :icon="RefreshLeft" :disabled="submitting" @click="submit(false)">{{
            t("manager.teaching.again")
          }}</el-button>
          <el-button type="primary" :icon="Check" :disabled="submitting" @click="submit(true)">{{
            t("manager.teaching.approve")
          }}</el-button>
        </div>
      </template>
    </ProDialog>
  </div>
</template>
<script setup lang="ts">
import { defHomeworkRecipientService } from "@manager/admin-module/api/manager/admin/v1/homework_recipient";
import { defHomeworkTaskService } from "@manager/admin-module/api/manager/admin/v1/homework_task";
import { ref, computed } from "vue";
import { Bell, Printer, List, Tickets, Promotion, View, RefreshLeft, Check, EditPen, Monitor } from "@element-plus/icons-vue";
import { t } from "@liujitcn/kratos-admin-core";
import { useAuthButtons } from "@liujitcn/kratos-admin-core/auth";
import ProDialog from "@liujitcn/kratos-admin-core/components/Dialog/ProDialog.vue";
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import type { ColumnProps, ProTableInstance } from "@liujitcn/kratos-admin-core/components/ProTable/interface";
import { buildPageRequest } from "@liujitcn/kratos-admin-core/table";
import type { PageRecipientsRequest, HomeworkRecipient } from "@manager/admin-module/rpc/manager/admin/v1/homework_recipient";
import type { TeachingQuestion } from "@manager/admin-module/rpc/manager/admin/v1/homework_task";
import { options, points, requestId, useTasks } from "../common";
import PrintSheet from "./PrintSheet.vue";
import ReleaseDialog from "../../answer/components/ReleaseDialog.vue";
import GradingDialog from "../../answer/components/GradingDialog.vue";
import SchoolMode from "../../exam/components/SchoolMode.vue";
const route = useRoute();
const props = defineProps<{ correction?: boolean }>();
const { BUTTONS } = useAuthButtons();
const { id, tasks, current, refresh } = useTasks(false);
const table = ref<ProTableInstance>();
const print = ref<InstanceType<typeof PrintSheet>>();
const release = ref<InstanceType<typeof ReleaseDialog>>();
const grading = ref<InstanceType<typeof GradingDialog>>();
const mode = ref<InstanceType<typeof SchoolMode>>();
const visible = ref(false);
const submitting = ref(false);
const selected = ref<HomeworkRecipient>();
const canCheck = computed(() => selected.value?.status === 2 && !!BUTTONS.value.checkCorrection);
const canReturn = computed(() => !!selected.value && [1, 6].includes(selected.value.status) && !!BUTTONS.value.returnHomework);
const reason = ref("");
const items = ref<TeachingQuestion[]>([]);
const seqs = ref<number[]>([]);
const receiptStatuses = computed(() => options("receipt"));
const linkedStatus = Number(route.query.status);
const columns = computed<ColumnProps[]>(() => [
  { type: "selection", width: 46, selectable: row => [3, 4, 5].includes(row.status) },
  { prop: "student_no", label: t("manager.teaching.no"), minWidth: 82 },
  { prop: "name", label: t("manager.teaching.student"), search: { el: "input" }, minWidth: 100 },
  {
    prop: "status",
    label: t("manager.teaching.receipt"),
    enum: receiptStatuses.value,
    tag: true,
    search: { el: "select", defaultValue: receiptStatuses.value.find(item => item.value === linkedStatus)?.value },
    minWidth: 110
  },
  {
    prop: "linked",
    label: t("manager.teaching.linked"),
    enum: [
      { value: true, label: t("manager.teaching.yes") },
      { value: false, label: t("manager.teaching.noLink") }
    ],
    search: { el: "select" },
    minWidth: 96
  },
  { prop: "round_no", label: t("manager.teaching.round"), minWidth: 75 },
  { prop: "channel", label: t("manager.teaching.channel"), enum: options("channel"), minWidth: 110 },
  { prop: "last_submitted_at", label: t("manager.teaching.submittedAt"), cellType: "datetime", minWidth: 170 },
  {
    prop: "overdue",
    label: t("manager.teaching.overdue"),
    render: ({ row }) => (row.overdue ? t("manager.teaching.yes") : "—"),
    minWidth: 80
  },
  { prop: "total_score", label: t("manager.teaching.total"), render: ({ row }) => points(row.total_score), minWidth: 78 },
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
        hidden: ({ row }) => !row.attempt_ids.length,
        onClick: ({ row }) => grading.value?.open(row.attempt_id, true)
      },
      {
        label: props.correction ? t("manager.teaching.check") : t("manager.teaching.history"),
        icon: EditPen,
        link: true,
        type: "primary",
        hidden: ({ row }) => !row.attempt_ids.length,
        onClick: ({ row }) => open(row as HomeworkRecipient)
      },
      {
        label: t("manager.teaching.device"),
        icon: Monitor,
        link: true,
        type: "primary",
        hidden: ({ row }) => !BUTTONS.value.openStudyMode || current.value?.status !== 2 || ![3, 4, 5].includes(row.status),
        onClick: ({ row }) => mode.value?.open(row.name, row.roster_id, row.id, false)
      }
    ]
  }
]);
/** 加载当前选择的作业接收记录。 */
async function requestRecipientsTable(params: PageRecipientsRequest) {
  if (!id.value) return { data: { list: [], total: 0 } };
  const result = await defHomeworkRecipientService.PageRecipients({
    ...buildPageRequest(params),
    name: params.name ?? "",
    id: id.value
  });
  return { data: { list: result.items, total: Number(result.total) } };
}
/** 仅提醒未交与待订正学生。 */
async function remind() {
  const recipient_ids = (table.value?.selectedListIds ?? []).map(String);
  await ElMessageBox.confirm(t("manager.teaching.remindCount", { count: recipient_ids.length }), current.value?.title);
  const result = await defHomeworkRecipientService.RemindRecipients({ id: id.value, recipient_ids, request_id: requestId() });
  ElMessage.success(t("manager.teaching.sent", { notified: result.notify_count, offline: result.offline_count }));
  table.value?.clearSelection();
}
/** 打开历史轮次和退回、订正复核表单。 */
async function open(row: HomeworkRecipient) {
  selected.value = row;
  reason.value = "";
  seqs.value = [];
  items.value = row.status === 6 ? (await defHomeworkTaskService.GetHomework({ id: row.homework_id })).items : [];
  visible.value = true;
}
/** 依据接收状态调用重交、订正或复核命令。 */
async function submit(approve: boolean) {
  if (submitting.value || (!canCheck.value && !canReturn.value)) return;
  const r = selected.value;
  if (!r || !reason.value.trim() || (r.status === 6 && !seqs.value.length)) {
    ElMessage.warning(t("manager.teaching.invalid"));
    return;
  }
  const params = { id: r.id, revision: r.revision, request_id: requestId() };
  submitting.value = true;
  try {
    if (r.status === 2)
      await defHomeworkRecipientService.CheckCorrection({ ...params, round_no: r.round_no, approve, feedback: reason.value });
    else
      await defHomeworkRecipientService.ReturnHomework({
        ...params,
        correction: r.status === 6,
        reason: reason.value,
        correction_seqs: seqs.value
      });
    visible.value = false;
    ElMessage.success(t("manager.teaching.saved"));
    await table.value?.getTableList();
  } finally {
    submitting.value = false;
  }
}
</script>
