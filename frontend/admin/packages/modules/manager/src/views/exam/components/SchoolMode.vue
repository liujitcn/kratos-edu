<template>
  <Teleport to="body">
    <div v-if="locked" class="school-mode">
      <el-card shadow="never">
        <template #header>
          <div class="bar">
            <b>{{ t("manager.teaching.device") }} · {{ student }}</b
            ><el-tag v-if="remaining !== undefined" type="warning">{{ clock }}</el-tag>
          </div>
        </template>
        <el-alert v-if="notice" type="warning" :closable="false" :title="t(notice)" />
        <template v-if="remaining === 0 && attempt">
          <el-button type="primary" :loading="busy" @click="submit(true)">{{ t("manager.teaching.submit") }}</el-button>
        </template>
        <template v-else-if="current && attempt">
          <el-space wrap>
            <el-button
              v-for="(q, i) in attempt.items"
              :key="q.seq"
              :type="i === index ? 'primary' : q.response.length ? 'success' : 'default'"
              :plain="i !== index"
              :disabled="busy"
              @click="move(i)"
              >{{ q.seq }}</el-button
            >
          </el-space>
          <p>{{ current.material }}</p>
          <h3>{{ current.seq }}. {{ current.stem }}</h3>
          <el-radio-group
            v-if="current.kind === 1 || current.kind === 3"
            :key="current.seq"
            :disabled="busy"
            :model-value="current.response[0]"
            @change="set([String($event)])"
          >
            <el-radio v-for="o in choices" :key="o.id" :value="o.id">{{ o.content }}</el-radio>
          </el-radio-group>
          <el-checkbox-group
            v-else-if="current.kind === 2"
            :disabled="busy"
            :model-value="current.response"
            @change="set($event.map(String))"
            ><el-checkbox v-for="o in choices" :key="o.id" :value="o.id">{{ o.content }}</el-checkbox></el-checkbox-group
          >
          <el-input
            v-else
            :model-value="current.response[0]"
            type="textarea"
            :rows="5"
            maxlength="4096"
            :disabled="busy"
            @input="set($event ? [$event] : [])"
          />
          <el-divider />
          <div class="bar">
            <el-space wrap>
              <el-button :disabled="busy || !index" @click="move(index - 1)">{{ t("manager.teaching.previous") }}</el-button>
              <el-button :disabled="busy || index === attempt.items.length - 1" @click="move(index + 1)">{{
                t("manager.teaching.next")
              }}</el-button>
              <el-button :disabled="busy" @click="set([])">{{ t("manager.teaching.clear") }}</el-button>
              <el-button :loading="busy" @click="move(index)">{{
                dirty ? t("manager.teaching.save") : t("manager.teaching.saved")
              }}</el-button>
            </el-space>
            <el-button type="primary" :disabled="busy" :icon="Check" @click="submit(false)">{{
              t("manager.teaching.submit")
            }}</el-button>
          </div>
        </template>
        <el-result v-else-if="finished" icon="success" :title="t('manager.teaching.handBack')" />
        <el-result v-else-if="failed" icon="warning" :title="t('manager.teaching.resumeHint')"
          ><template #extra
            ><el-button type="primary" @click="start">{{ t("manager.teaching.resume") }}</el-button></template
          ></el-result
        >
        <el-skeleton v-else animated />
        <el-button class="exit" :disabled="busy" link @click="exit">{{ t("manager.teaching.exit") }}</el-button>
      </el-card>
    </div>
  </Teleport>
</template>
<script setup lang="ts">
import { defAnswerAttemptService } from "@manager/admin-module/api/manager/app/v1/answer_attempt";
import { defAnswerItemService } from "@manager/admin-module/api/manager/app/v1/answer_item";
import { defStudentModeSessionService } from "@manager/admin-module/api/manager/app/v1/student_mode_session";
import { ref, computed, onBeforeUnmount } from "vue";
import { Check } from "@element-plus/icons-vue";
import { t } from "@liujitcn/kratos-admin-core";
import { confirmAction, handleConfirmDismissal } from "@liujitcn/kratos-admin-core/utils";
import { useUserStore } from "@liujitcn/kratos-admin-core/stores/runtime";
import { LOGIN_URL } from "@liujitcn/kratos-admin-core/config";
import type { TaskRef } from "@manager/admin-module/rpc/manager/common/v1/task_ref";
import type { StartAttemptResponse } from "@manager/admin-module/rpc/manager/app/v1/answer_attempt";
import { requestId } from "../../homework/common";
const router = useRouter();
const user = useUserStore();
const locked = ref(false);
const busy = ref(false);
const failed = ref(false);
const notice = ref("");
const finished = ref(false);
const dirty = ref(false);
const student = ref("");
const task = ref<TaskRef>();
const attempt = ref<StartAttemptResponse>();
const index = ref(0);
const remaining = ref<number>();
const current = computed(() => attempt.value?.items[index.value]);
const clock = computed(
  () => Math.floor((remaining.value ?? 0) / 60) + ":" + String((remaining.value ?? 0) % 60).padStart(2, "0")
);
const choices = computed(() =>
  current.value?.kind === 3
    ? [
        { id: "true", content: t("manager.teaching.right") },
        { id: "false", content: t("manager.teaching.wrong") }
      ]
    : (current.value?.options ?? [])
);
let submitId = "";
let timer: number | undefined;
let autosave: number | undefined;
let unblock: (() => void) | undefined;
/** 验证单个班内学生后隔离工作台，交接期间禁止返回成人界面。 */
async function open(name: string, roster_id: string, id: string, exam: boolean) {
  if (locked.value || busy.value) return;
  busy.value = true;
  try {
    const confirmed = await confirmAction(t("manager.teaching.handover", { name }), {
      title: t("manager.teaching.device")
    }).catch(handleConfirmDismissal);
    if (!confirmed) return;
    const task_ref: TaskRef = {
      target: exam
        ? { $case: "exam_candidate_id", exam_candidate_id: id }
        : { $case: "homework_recipient_id", homework_recipient_id: id }
    };
    const result = await defStudentModeSessionService.OpenStudyMode({ learner: { $case: "roster_id", roster_id }, task_ref });
    const app = document.getElementById("app");
    if (app) app.inert = true;
    locked.value = true;
    student.value = result.display_name;
    task.value = task_ref;
    unblock = router.beforeEach(() => !locked.value);
  } finally {
    busy.value = false;
  }
  await start();
}
/** 恢复服务器最后保存的答题进度，以服务器时间校正倒计时。 */
async function start() {
  if (busy.value || attempt.value) return;
  busy.value = true;
  failed.value = false;
  try {
    const res = await defAnswerAttemptService.StartAttempt({ task: task.value, request_id: requestId() });
    attempt.value = res;
    if (res.deadline_at) {
      const end = performance.now() + Date.parse(res.deadline_at) - Date.parse(res.server_time);
      timer = window.setInterval(() => {
        remaining.value = Math.max(0, Math.ceil((end - performance.now()) / 1000));
        if (!remaining.value && !busy.value) void submit(true);
      }, 300);
    }
  } catch {
    failed.value = true;
  } finally {
    busy.value = false;
  }
}
/** 保存输入值，输入暂停后自动写回。 */
function set(value: string[]) {
  if (!current.value || busy.value || remaining.value === 0) return;
  notice.value = "";
  current.value.response = value;
  dirty.value = true;
  window.clearTimeout(autosave);
  autosave = window.setTimeout(() => void move(index.value), 900);
}
/** 自动保存、翻页和交卷共用版本写入，失败时保留本地答案。 */
async function persist() {
  window.clearTimeout(autosave);
  if (!dirty.value) return true;
  if (!attempt.value || !current.value || remaining.value === 0) return false;
  try {
    const result = await defAnswerItemService.SaveResponse({
      id: attempt.value.attempt_id,
      seq: current.value.seq,
      revision: attempt.value.revision,
      response: current.value.response
    });
    attempt.value.revision = result.revision;
    submitId = "";
    dirty.value = false;
    notice.value = "";
    return true;
  } catch {
    notice.value = "manager.teaching.saveFailed";
    return false;
  }
}
/** 只有保存成功后才切换题目。 */
async function move(i: number) {
  if (busy.value || remaining.value === 0) return;
  busy.value = true;
  try {
    if (await persist()) index.value = i;
  } finally {
    busy.value = false;
  }
}
/** 手动交卷需核对未答题，到时只结算已确认内容。同一版本失败后沿用原请求号。 */
async function submit(expired: boolean) {
  if (!attempt.value || busy.value) return;
  busy.value = true;
  try {
    if (!expired) {
      if (!(await persist())) return;
      const confirmed = await confirmAction(
        t("manager.teaching.confirmSubmit", { count: attempt.value.items.filter(q => !q.response.length).length }),
        { title: t("manager.teaching.submit") }
      ).catch(handleConfirmDismissal);
      if (!confirmed) return;
    }
    if (remaining.value === 0) {
      window.clearInterval(timer);
      window.clearTimeout(autosave);
    }
    submitId ||= requestId();
    await defAnswerAttemptService.SubmitAttempt({
      id: attempt.value.attempt_id,
      revision: attempt.value.revision,
      request_id: submitId
    });
    finish();
  } catch {
    notice.value = "manager.teaching.submitFailed";
  } finally {
    busy.value = false;
  }
}
/** 清空本机答案与登录缓存，下一位使用者须重新验证。 */
function finish() {
  window.clearInterval(timer);
  window.clearTimeout(autosave);
  notice.value = "";
  attempt.value = undefined;
  student.value = "";
  finished.value = true;
  user.clearAuthData();
}
/** 成人取回设备后安全退出，服务端会话已结束时直接重新登录。 */
async function exit() {
  if (busy.value) return;
  busy.value = true;
  try {
    if (!finished.value) {
      const confirmed = await confirmAction(t("manager.teaching.exitConfirm"), {
        title: t("manager.teaching.exit")
      }).catch(handleConfirmDismissal);
      if (!confirmed) return;
      try {
        await defStudentModeSessionService.EndStudyMode({});
      } catch {
        // 服务端会话可能已过期，仍须清除本机凭据并返回登录页。
      }
      finish();
    }
    unblock?.();
    window.location.replace(router.resolve(LOGIN_URL).href);
  } finally {
    busy.value = false;
  }
}
onBeforeUnmount(() => {
  window.clearInterval(timer);
  window.clearTimeout(autosave);
  unblock?.();
});
defineExpose({ open });
</script>
<style scoped lang="scss">
.school-mode {
  position: fixed;
  inset: 0;
  z-index: 1900;
  background: var(--el-bg-color-page);
  overflow: auto;
  padding: 5vh 4vw;
}
.el-card {
  max-width: 820px;
  margin: auto;
}
.bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
.el-radio-group,
.el-checkbox-group {
  display: grid;
  gap: 12px;
}
h3,
p {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.exit {
  margin-top: 28px;
}
</style>
