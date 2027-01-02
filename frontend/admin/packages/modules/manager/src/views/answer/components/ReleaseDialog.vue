<template>
  <ProDialog
    v-model="visible"
    :title="title"
    width="min(540px,94%)"
    :confirm-text="t('manager.teaching.release')"
    :confirm-loading="submitting"
    destroy-on-close
    @confirm="save"
  >
    <el-alert type="info" :title="t('manager.teaching.visibilityHint')" :closable="false" />
    <el-checkbox-group v-model="flags" :disabled="submitting">
      <el-checkbox :value="1" @change="!$event && (flags = [])">{{ t("manager.teaching.openScore") }}</el-checkbox>
      <el-checkbox :value="2" :disabled="!flags.includes(1)">{{ t("manager.teaching.review") }}</el-checkbox>
      <el-checkbox :value="4" :disabled="!flags.includes(1)">{{ t("manager.teaching.share") }}</el-checkbox>
    </el-checkbox-group>
  </ProDialog>
</template>
<script setup lang="ts">
import { defExamSessionService } from "@manager/admin-module/api/manager/admin/v1/exam_session";
import { defHomeworkTaskService } from "@manager/admin-module/api/manager/admin/v1/homework_task";
import { ref } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import ProDialog from "@liujitcn/kratos-admin-core/components/Dialog/ProDialog.vue";
import type { ReleaseFlag } from "@manager/admin-module/rpc/manager/common/v1/enum";
import { requestId } from "../../homework/common";
const emit = defineEmits<{ saved: [] }>();
const visible = ref(false);
const submitting = ref(false);
const flags = ref<ReleaseFlag[]>([]);
const title = ref("");
const id = ref("");
const exam = ref(false);
const revision = ref(0);
/** 读取最新权限及资源版本。 */
async function open(target: string, isExam: boolean) {
  const row = isExam
    ? (await defExamSessionService.GetExam({ id: target })).exam
    : (await defHomeworkTaskService.GetHomework({ id: target })).homework;
  if (!row) return;
  id.value = target;
  exam.value = isExam;
  revision.value = row.revision;
  flags.value = [...row.release_flags];
  title.value = row.title;
  visible.value = true;
}
/** 将显式开放项传给服务端，空列表关闭共享。 */
async function save() {
  if (submitting.value) return;
  submitting.value = true;
  try {
    const req = { id: id.value, revision: revision.value, release_flags: flags.value, request_id: requestId() };
    if (exam.value) await defExamSessionService.ReleaseExam(req);
    else await defHomeworkTaskService.ReleaseHomework(req);
    visible.value = false;
    ElMessage.success(t("manager.teaching.saved"));
    emit("saved");
  } finally {
    submitting.value = false;
  }
}
defineExpose({ open });
</script>
