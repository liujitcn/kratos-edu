<template>
  <div class="table-box">
    <ClassroomPicker v-model="roomId" v-model:campus-scope="campusScope" :campuses="campuses" :rooms="rooms" />
    <el-alert v-if="room && !manager" :title="t('manager.classroom.denied')" type="warning" :closable="false" />
    <ProTable
      v-else-if="ready"
      ref="table"
      :key="roomId"
      row-key="id"
      :columns="columns"
      :header-actions="manager ? headerActions : []"
      :request-api="manager ? requestApplicationTable : undefined"
    />
    <ProDialog
      v-model="visible"
      :title="t('manager.classroom.review')"
      width="min(860px, 94vw)"
      :close-on-click-modal="false"
      :close-on-press-escape="!busy"
      :show-close="!busy"
      destroy-on-close
      @closed="reset"
    >
      <div v-for="entry in entries" :key="entry.item.id" class="decision">
        <div class="summary">
          <div>
            <el-tag>{{ entry.item.purpose === 1 ? t("manager.classroom.parent") : t("manager.classroom.collaborator") }}</el-tag>
            <strong>{{ entry.item.applicant_name }}</strong>
          </div>
          <div v-if="entry.item.purpose === 1">
            {{ t("manager.classroom.claim") }}　{{ entry.item.claimed_name }} · {{ entry.item.claimed_no || "—" }}
          </div>
          <div v-else>{{ subjectText(entry.item.subject_ids) }}</div>
          <el-text size="small" type="info">{{ new Date(entry.item.applied_at).toLocaleString() }}</el-text>
        </div>
        <div class="review">
          <template v-if="canReview(entry)">
            <el-alert
              v-if="entry.item.purpose === 1 && (rosterNames.get(entry.item.claimed_name) ?? 0) > 1"
              type="warning"
              :closable="false"
              show-icon
              :title="t('manager.classroom.rosterDuplicateName')"
            />
            <el-select
              v-if="entry.item.purpose === 1"
              v-model="entry.roster"
              clearable
              filterable
              :disabled="busy"
              :placeholder="t('manager.classroom.match')"
              @change="entry.checked = false"
            >
              <el-option
                v-for="row in students"
                :key="row.id"
                :value="row.id"
                :label="row.roster_no + ' · ' + row.display_name + (row.linked ? ' · ' + t('manager.classroom.linked') : '')"
              />
            </el-select>
            <el-checkbox v-model="entry.checked" :disabled="busy || (entry.item.purpose === 1 && !entry.roster)">{{
              t("manager.classroom.confirmMatch")
            }}</el-checkbox>
            <el-input v-model="entry.reason" :disabled="busy" maxlength="255" :placeholder="t('manager.classroom.reason')" />
          </template>
          <template v-else>
            <el-text>{{ statuses.find(x => x.value === entry.item.status)?.label }}</el-text>
            <el-text v-if="entry.item.reason">{{ entry.item.reason }}</el-text>
          </template>
          <el-text v-if="entry.error" type="danger">{{ entry.error }}</el-text>
        </div>
      </div>
      <template #footer>
        <el-button :disabled="busy" @click="visible = false">{{ t("common.action.close") }}</el-button>
        <template v-if="pendingEntries.length && BUTTONS.reviewClassroomApplications">
          <el-button
            type="danger"
            plain
            :icon="icons.reject"
            :disabled="busy || pendingEntries.some(x => !x.reason.trim())"
            @click="submit(false)"
            >{{ t("manager.classroom.reject") }}</el-button
          >
          <el-button
            type="primary"
            :icon="icons.confirm"
            :loading="busy"
            :disabled="busy || pendingEntries.some(x => !x.checked)"
            @click="submit(true)"
            >{{ pendingEntries.length === 1 ? t("manager.classroom.approve") : t("manager.classroom.batch") }}</el-button
          >
        </template>
      </template>
    </ProDialog>
  </div>
</template>
<script setup lang="ts">
import { defClassroomApplicationService } from "@manager/admin-module/api/manager/admin/v1/classroom_application";
import { computed, ref } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import { useAuthButtons } from "@liujitcn/kratos-admin-core/auth";
import ProDialog from "@liujitcn/kratos-admin-core/components/Dialog/ProDialog.vue";
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import type { ColumnProps, HeaderActionProps, ProTableInstance } from "@liujitcn/kratos-admin-core/components/ProTable/interface";
import { buildPageRequest } from "@liujitcn/kratos-admin-core/table";
import ClassroomPicker from "../components/ClassroomPicker.vue";
import { watch } from "vue";
import type {
  ClassroomApplication,
  PageClassroomApplicationsRequest
} from "@manager/admin-module/rpc/manager/admin/v1/classroom_application";
import type { RosterStudent } from "@manager/admin-module/rpc/manager/admin/v1/classroom_student";
import { ApplicationStatus } from "@manager/admin-module/rpc/manager/common/v1/enum";
import { useClassroom, useClassroomCatalog, loadEnrolled } from "../shared";
defineOptions({ name: "ClassroomApplications", inheritAttrs: false });

/** 每项独立保留核对结果、请求号和最近一次提交的错误信息。 */
interface ReviewEntry {
  item: ClassroomApplication;
  roster: string;
  checked: boolean;
  stale: boolean;
  reason: string;
  request: string;
  fingerprint: string;
  error: string;
}
const { BUTTONS } = useAuthButtons();
const { room, rooms, allRooms, roomId, ready, manager, campusScope, campuses } = useClassroom();
const { subjectText } = useClassroomCatalog();
const router = useRouter();
const route = useRoute();
const table = ref<ProTableInstance>();
const busy = ref(false),
  visible = ref(false);
const entries = ref<ReviewEntry[]>([]);
const students = ref<RosterStudent[]>([]);
const pendingEntries = computed(() => entries.value.filter(canReview));
const rosterNames = computed(() => {
  const counts = new Map<string, number>();
  for (const row of students.value) counts.set(row.display_name, (counts.get(row.display_name) ?? 0) + 1);
  return counts;
});
const icons = { reject: Close, confirm: Check };
const statuses = computed(() => [
  { label: t("manager.classroom.pending"), value: 1, tagType: "warning" },
  { label: t("manager.classroom.approved"), value: 2, tagType: "success" },
  { label: t("manager.classroom.rejected"), value: 3, tagType: "danger" },
  { label: t("manager.classroom.withdrawn"), value: 4, tagType: "info" },
  { label: t("manager.classroom.expired"), value: 5, tagType: "info" },
  { label: t("manager.classroom.closed"), value: 6, tagType: "info" }
]);
const headerActions = computed<HeaderActionProps[]>(() => [
  {
    label: t("manager.classroom.qr"),
    icon: Camera,
    type: "primary",
    onClick: () => {
      void router.push({ name: "ClassroomInvite", query: { classroom_id: roomId.value } });
    }
  },
  {
    label: t("manager.classroom.batch"),
    icon: Finished,
    type: "success",
    hidden: () => !BUTTONS.value.reviewClassroomApplications,
    disabled: ({ selectedList }) => !selectedList.length || selectedList.some(row => row.status !== 1),
    onClick: ({ selectedList }) => open(selectedList as ClassroomApplication[])
  }
]);
const columns = computed<ColumnProps[]>(() => [
  { type: "selection", width: 50 },
  { prop: "applicant_name", label: t("manager.classroom.applicant"), minWidth: 130 },
  {
    prop: "purpose",
    label: t("manager.classroom.purpose"),
    minWidth: 115,
    enum:
      room.value?.role === 1
        ? [
            { label: t("manager.classroom.parent"), value: 1 },
            { label: t("manager.classroom.collaborator"), value: 2 }
          ]
        : [{ label: t("manager.classroom.parent"), value: 1 }],
    search: { el: "select" }
  },
  {
    prop: "claimed_name",
    label: t("manager.classroom.claim"),
    minWidth: 125,
    render: ({ row }) => (row.purpose === 2 ? subjectText(row.subject_ids) : row.claimed_name)
  },
  { prop: "claimed_no", label: t("manager.classroom.rosterNo"), minWidth: 105 },
  { prop: "applied_at", label: t("manager.classroom.applicationTime"), minWidth: 175, cellType: "datetime" },
  { prop: "status", label: t("common.field.status"), tag: true, enum: statuses.value, search: { el: "select" }, minWidth: 110 },
  {
    prop: "operation",
    label: t("common.field.operation"),
    cellType: "actions",
    minWidth: 140,
    actions: [
      {
        label: t("manager.classroom.review"),
        icon: Check,
        type: "primary",
        link: true,
        hidden: ({ row }) => row.status !== 1 || !BUTTONS.value.reviewClassroomApplications,
        onClick: ({ row }) => open([row as ClassroomApplication])
      },
      {
        label: t("common.action.detail"),
        icon: View,
        type: "primary",
        link: true,
        hidden: ({ row }) => row.status === 1 && BUTTONS.value.reviewClassroomApplications,
        onClick: ({ row }) => open([row as ClassroomApplication])
      }
    ]
  }
]);
watch(roomId, reset);
watch([ready, () => route.fullPath], openNotification);

/** 按原班级和申请重新核权，已处理或失效的通知不能发起审批。 */
async function openNotification() {
  const { classroom_id, application_id } = route.query;
  if (!ready.value || route.name !== "ClassroomApplications" || typeof application_id !== "string") return;
  reset();
  const target = allRooms.value.find(item => item.id === classroom_id);
  if (!target || !(target.role === 1 || target.is_head_teacher) || !/^[1-9]\d{0,18}$/.test(application_id)) {
    ElMessage.warning(t("manager.classroom.noticeUnavailable"));
    return;
  }
  if (!rooms.value.some(item => item.id === target.id)) campusScope.value = undefined;
  roomId.value = target.id;
  const result = await defClassroomApplicationService.PageClassroomApplications({ id: target.id, application_id, status: 1 });
  if (route.query.application_id !== application_id || roomId.value !== target.id) return;
  const item = result.items.find(entry => entry.id === application_id && entry.status === 1);
  if (item) await open([item]);
  else ElMessage.warning(t("manager.classroom.noticeUnavailable"));
}

/** 用当前班级权限重新请求，服务端对协作老师申请再次隔离。 */
async function requestApplicationTable(params: PageClassroomApplicationsRequest) {
  const data = await defClassroomApplicationService.PageClassroomApplications(buildPageRequest({ ...params, id: roomId.value }));
  return { data: { list: data.items, total: Number(data.total) } };
}

/** 打开核对时不按姓名或编号自动匹配，重名学生由老师确认。 */
async function open(items: ClassroomApplication[]) {
  const id = roomId.value;
  const rows = items.some(item => item.purpose === 1 && item.status === 1) ? await loadEnrolled(id) : [];
  if (id !== roomId.value) return;
  students.value = rows;
  entries.value = items.map(item => ({
    item,
    roster: "",
    reason: "",
    checked: false,
    stale: false,
    request: "",
    fingerprint: "",
    error: ""
  }));
  visible.value = true;
}

/** 旧版本和已结束的记录只展示处理结果，避免用旧资料再次审批。 */
function canReview(entry: ReviewEntry) {
  return entry.item.status === ApplicationStatus.APPLICATION_STATUS_PENDING && !entry.stale;
}

/** 按所见版本逐条提交，部分失败保留未通过的核对行。 */
async function submit(approve: boolean) {
  const pending = pendingEntries.value;
  if (busy.value || !pending.length || pending.some(entry => (approve ? !entry.checked : !entry.reason.trim()))) return;
  const id = roomId.value;
  const decisions = pending.map(entry => {
    const { item, reason, roster } = entry;
    const fingerprint = JSON.stringify([approve, reason, roster]);
    if (entry.fingerprint !== fingerprint) {
      entry.request = crypto.randomUUID();
      entry.fingerprint = fingerprint;
    }
    return {
      application_id: item.id,
      application_version: item.application_version,
      approve,
      reason,
      request_id: entry.request,
      roster_id: approve && item.purpose === 1 ? roster : undefined
    };
  });
  busy.value = true;
  try {
    const result = await defClassroomApplicationService.ReviewClassroomApplications({ id, decisions });
    if (id !== roomId.value) return;
    const outcomes = new Map(result.items.map(row => [row.application_id, row]));
    const failed = result.items.filter(row => row.error_reason).length;
    entries.value = entries.value.filter(entry => {
      const outcome = outcomes.get(entry.item.id);
      if (!outcome) return true;
      if (!outcome.error_reason) return false;
      entry.error = outcome.error_message || outcome.error_reason;
      entry.checked = false;
      entry.stale = outcome.application_version !== entry.item.application_version;
      entry.item = {
        ...entry.item,
        status: outcome.error_reason === "APPLICATION_EXPIRED" ? ApplicationStatus.APPLICATION_STATUS_EXPIRED : outcome.status
      };
      return true;
    });
    table.value?.clearSelection();
    if (!entries.value.length) visible.value = false;
    if (failed) ElMessage.warning(t("manager.classroom.checkFailed", { count: failed }));
    else ElMessage.success(t("manager.classroom.saved"));
    await table.value?.getTableList();
    if (id !== roomId.value || !pendingEntries.value.some(entry => entry.item.purpose === 1)) return;
    const rows = await loadEnrolled(id);
    if (id !== roomId.value) return;
    students.value = rows;
    for (const entry of pendingEntries.value) {
      if (entry.roster && !rows.some(row => row.id === entry.roster)) entry.roster = "";
    }
  } finally {
    busy.value = false;
  }
}

/** 清除上次班级或对话框的学生信息。 */
function reset() {
  visible.value = false;
  entries.value = [];
  students.value = [];
}
</script>
<style scoped lang="scss">
.decision {
  display: grid;
  grid-template-columns: 1fr 1.1fr;
  gap: 20px;
  padding: 16px 0;
  border-bottom: 1px solid var(--el-border-color-light);
}
.summary,
.review {
  display: flex;
  flex-direction: column;
  gap: 10px;
  align-items: flex-start;
  min-width: 0;
}
.summary strong {
  margin-left: 10px;
}
@media (max-width: 650px) {
  .decision {
    grid-template-columns: 1fr;
  }
}
</style>
