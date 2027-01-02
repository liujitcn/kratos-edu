<template>
  <div class="table-box">
    <ClassroomPicker v-model="roomId" v-model:campus-scope="campusScope" :campuses="campuses" :rooms="rooms" />
    <div v-if="room" class="card invite">
      <el-alert v-if="!manager" type="warning" :closable="false" :title="t('manager.classroom.denied')" />
      <template v-else>
        <el-space wrap>
          <el-radio-group v-model="purpose" :disabled="busy">
            <el-radio-button :value="1">{{ t("manager.classroom.guardianInvite") }}</el-radio-button>
            <el-radio-button v-if="room.role === 1" :value="2">{{ t("manager.classroom.teacherInvite") }}</el-radio-button>
          </el-radio-group>
          <el-select
            v-if="purpose === 2"
            v-model="selected"
            multiple
            :disabled="busy"
            :placeholder="t('manager.classroom.subjects')"
            style="width: 260px"
          >
            <el-option v-for="item in subjects" :key="item.value" v-bind="item" />
          </el-select>
          <el-button
            v-if="BUTTONS.getClassroomInviteQr"
            type="primary"
            :icon="icons.qr"
            :loading="busy"
            :disabled="purpose === 2 && !selected.length"
            @click="issue(false)"
            >{{ t("manager.classroom.qr") }}</el-button
          >
        </el-space>
        <el-text>{{ hint }}</el-text>
        <el-space wrap>
          <el-tag type="info">{{ t("manager.classroom.qrLifetime") }}</el-tag>
          <el-tag type="info">{{ t("manager.classroom.applicationLifetime") }}</el-tag>
          <el-button
            v-if="router.hasRoute('ClassroomApplications')"
            :icon="icons.applications"
            link
            type="primary"
            @click="showApplications"
          >
            {{ t("manager.classroom.showApplications") }}
          </el-button>
        </el-space>
        <div v-if="invite" class="code">
          <h2>{{ room.name }} · {{ heading }}</h2>
          <el-text v-if="purpose === 2">{{ subjectText(selected) }}</el-text>
          <img v-if="seconds" :src="src" :alt="heading" />
          <el-result v-else icon="warning" :title="t('manager.classroom.expired')" />
          <el-text v-if="seconds" :type="seconds > 30 ? 'primary' : 'danger'" size="large">{{ remaining }}</el-text>
          <el-space wrap>
            <el-button type="primary" :disabled="!seconds" :icon="icons.project" @click="project = true">{{
              t("manager.classroom.project")
            }}</el-button>
            <el-button v-if="BUTTONS.getClassroomInviteQr" :icon="icons.refresh" :loading="busy" @click="issue(true)">{{
              t("manager.classroom.refresh")
            }}</el-button>
            <el-button
              v-if="BUTTONS.stopClassroomInvite"
              type="danger"
              plain
              :icon="icons.stop"
              :disabled="busy || !seconds"
              @click="stop"
              >{{ t("manager.classroom.stop") }}</el-button
            >
          </el-space>
        </div>
      </template>
    </div>
    <el-dialog v-model="project" fullscreen append-to-body destroy-on-close :title="heading" class="classroom-projection">
      <div v-if="invite && room" class="code projection">
        <h1>{{ room.name }} · {{ heading }}</h1>
        <div v-if="purpose === 2">{{ subjectText(selected) }}</div>
        <img v-if="seconds" :src="src" :alt="heading" />
        <el-result v-else icon="warning" :title="t('manager.classroom.expired')" />
        <strong v-if="seconds">{{ remaining }}</strong>
        <span>{{ hint }}</span>
      </div>
    </el-dialog>
  </div>
</template>
<script setup lang="ts">
import { defClassroomInviteService } from "@manager/admin-module/api/manager/admin/v1/classroom_invite";
import { computed, ref } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import { useAuthButtons } from "@liujitcn/kratos-admin-core/auth";
import ClassroomPicker from "../components/ClassroomPicker.vue";
import { onDeactivated, onUnmounted, watch } from "vue";
import qrcode from "qrcode-generator";
import type { GetClassroomInviteQrResponse } from "@manager/admin-module/rpc/manager/admin/v1/classroom_invite";
import { useClassroom, useClassroomCatalog } from "../shared";
defineOptions({ name: "ClassroomInvite", inheritAttrs: false });

const { BUTTONS } = useAuthButtons();
const { room, rooms, roomId, manager, campusScope, campuses } = useClassroom();
const { subjects, subjectText } = useClassroomCatalog();
const route = useRoute();
const router = useRouter();
const icons = { qr: Camera, project: Expand, refresh: Refresh, stop: SwitchButton, applications: Tickets };
const selected = ref<string[]>([]);
const purpose = ref<1 | 2>(1);
const busy = ref(false),
  project = ref(false);
const invite = ref<GetClassroomInviteQrResponse>();
const seconds = ref(0);
let timer: ReturnType<typeof setInterval> | undefined;
const heading = computed(() =>
  purpose.value === 1 ? t("manager.classroom.guardianInvite") : t("manager.classroom.teacherInvite")
);
const hint = computed(() => (purpose.value === 1 ? t("manager.classroom.guardianHint") : t("manager.classroom.teacherHint")));
const remaining = computed(() =>
  t("manager.classroom.remaining", {
    time: [Math.floor(seconds.value / 60), seconds.value % 60].map(n => String(n).padStart(2, "0")).join(":")
  })
);
const src = computed(() => {
  if (!invite.value) return "";
  const code = qrcode(0, "M");
  code.addData(invite.value.token);
  code.make();
  return code.createDataURL(14, 56);
});
watch(roomId, () => {
  selected.value = [];
  purpose.value = route.query.purpose === "2" && room.value?.role === 1 ? 2 : 1;
});
watch([roomId, purpose, selected], clear, { deep: true });
onDeactivated(clear);
onUnmounted(clear);

/** 打开当前班级的家校申请，继续核对已扫码提交的记录。 */
function showApplications() {
  void router.push({ name: "ClassroomApplications", query: { classroom_id: roomId.value } });
}

/** 切换班级、学科或用途时移除旧码，投屏期间不显示其他业务信息。 */
function clear() {
  if (timer !== undefined) clearInterval(timer);
  invite.value = undefined;
  project.value = false;
  seconds.value = 0;
}

/** 首次展示复用当前有效邀请，主动刷新立即废止旧码。 */
async function issue(refresh: boolean) {
  if (busy.value || !manager.value) return;
  const id = roomId.value;
  const type = purpose.value;
  busy.value = true;
  try {
    const data = await defClassroomInviteService.GetClassroomInviteQr({
      id,
      purpose: type,
      refresh,
      subject_ids: type === 2 ? [...selected.value] : []
    });
    if (id !== roomId.value || type !== purpose.value) return;
    clear();
    invite.value = data;
    const expires = Date.now() + data.valid_seconds * 1000;
    seconds.value = data.valid_seconds;
    timer = setInterval(() => {
      seconds.value = Math.max(0, Math.ceil((expires - Date.now()) / 1000));
      if (!seconds.value) clearInterval(timer);
    }, 1000);
  } finally {
    busy.value = false;
  }
}

/** 以邀请 ID 和版本停止扫码，不改变已有申请。 */
async function stop() {
  if (!invite.value || busy.value) return;
  const { invite_id, version_no, purpose } = invite.value;
  busy.value = true;
  try {
    await defClassroomInviteService.StopClassroomInvite({ id: roomId.value, invite_id, version_no, purpose });
    clear();
    ElMessage.success(t("manager.classroom.saved"));
  } finally {
    busy.value = false;
  }
}
</script>
<style scoped lang="scss">
.invite {
  padding: 22px;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 16px;
  overflow: auto;
  min-height: 450px;
}
.code {
  align-self: stretch;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 16px;
  text-align: center;
  line-height: 1.5;
}
.code img {
  width: min(300px, 82vw);
  image-rendering: pixelated;
  background: white;
}
.code h1,
.code h2 {
  margin: 0;
}
.projection {
  min-height: 80vh;
  justify-content: center;
  font-size: clamp(18px, 2.5vh, 32px);
  color: var(--el-text-color-primary);
}
.projection img {
  width: min(53vh, 78vw);
}
.projection strong {
  color: var(--el-color-primary);
  font-variant-numeric: tabular-nums;
}
</style>
