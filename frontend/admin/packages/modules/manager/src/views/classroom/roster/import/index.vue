<template>
  <div class="table-box">
    <ClassroomPicker v-model="roomId" v-model:campus-scope="campusScope" :campuses="campuses" :rooms="rooms" />
    <div v-if="room" class="card import">
      <el-alert v-if="!manager" :title="t('manager.classroom.denied')" type="warning" :closable="false" />
      <template v-else>
        <el-space wrap>
          <el-button :icon="icons.download" @click="download">{{ t("manager.classroom.sample") }}</el-button>
          <el-text type="info">{{ t("manager.classroom.hint") }}</el-text>
        </el-space>
        <el-upload
          v-if="BUTTONS.checkRosterImport"
          :key="roomId"
          drag
          accept=".csv,.xlsx"
          :show-file-list="false"
          :auto-upload="false"
          :disabled="busy"
          :on-change="check"
        >
          <el-icon size="40" color="var(--el-color-primary)"><component :is="icons.upload" /></el-icon>
          <div>{{ t("manager.classroom.upload") }}</div>
        </el-upload>
        <el-progress v-if="busy" :percentage="100" indeterminate :show-text="false" />
        <template v-if="result">
          <el-space wrap>
            <el-tag>{{ filename }}</el-tag>
            <el-text :type="result.error_count ? 'danger' : 'success'">{{
              t("manager.classroom.importSummary", { valid: result.valid_count, errors: result.error_count })
            }}</el-text>
            <el-button
              v-if="BUTTONS.importRoster"
              type="primary"
              :icon="icons.check"
              :disabled="result.error_count > 0 || !result.valid_count"
              :loading="busy"
              @click="submit"
              >{{ t("manager.classroom.confirmImport") }}</el-button
            >
          </el-space>
          <el-table v-if="result.issues.length" :data="result.issues" border max-height="230">
            <el-table-column prop="row" :label="t('manager.classroom.row')" width="100" />
            <el-table-column prop="column" :label="t('manager.classroom.column')" width="150" />
            <el-table-column :label="t('manager.classroom.check')"
              ><template #default="{ row }"
                ><el-text :type="row.warning ? 'warning' : 'danger'">{{ row.message }}</el-text></template
              ></el-table-column
            >
          </el-table>
          <el-table v-if="result.preview.length" :data="result.preview" border max-height="360">
            <el-table-column prop="roster_no" :label="t('manager.classroom.rosterNo')" />
            <el-table-column prop="display_name" :label="t('manager.classroom.student')" />
          </el-table>
        </template>
      </template>
    </div>
  </div>
</template>
<script setup lang="ts">
import { defClassroomStudentService } from "@manager/admin-module/api/manager/admin/v1/classroom_student";
import { ref, watch } from "vue";
import type { UploadFile } from "element-plus";
import { t } from "@liujitcn/kratos-admin-core";
import { useAuthButtons } from "@liujitcn/kratos-admin-core/auth";
import { defFileService } from "@liujitcn/kratos-admin-core/api/base/v1/file";
import type { CheckRosterImportResponse } from "@manager/admin-module/rpc/manager/admin/v1/classroom_student";
import ClassroomPicker from "../../components/ClassroomPicker.vue";
import { useClassroom } from "../../shared";
defineOptions({ name: "ClassroomRosterImport", inheritAttrs: false });
const { BUTTONS } = useAuthButtons();
const icons = { download: Download, check: Check, upload: Document };
const { room, rooms, roomId, manager, campusScope, campuses } = useClassroom();
const router = useRouter();
const busy = ref(false),
  filename = ref(""),
  url = ref("");
const result = ref<CheckRosterImportResponse>();
watch(roomId, () => {
  result.value = undefined;
  url.value = "";
});

/** 下载当前语言的 UTF-8 名册模板，不放入示例学生记录。 */
function download() {
  const file = URL.createObjectURL(new Blob(["\uFEFF", t("manager.classroom.csvHeader"), "\r\n"], { type: "text/csv;charset=utf-8" }));
  const anchor = document.createElement("a");
  anchor.href = file;
  anchor.download = "roster.csv";
  anchor.click();
  URL.revokeObjectURL(file);
}

/** 先上传到受管私有目录，切换班级或换文件时使旧结果失效。 */
async function check(file: UploadFile) {
  if (!file.raw || busy.value) return;
  const id = roomId.value;
  busy.value = true;
  result.value = undefined;
  try {
    const uploaded = await defFileService.UploadFile(file.raw, "edu-roster");
    const summary = await defClassroomStudentService.CheckRosterImport({ id, file_url: uploaded.url });
    if (id !== roomId.value) return;
    filename.value = file.name;
    url.value = uploaded.url;
    result.value = summary;
  } finally {
    busy.value = false;
  }
}

/** 仅确认同一文件、同一班级和同一校验摘要。 */
async function submit() {
  if (!result.value || busy.value || result.value.error_count) return;
  const id = roomId.value;
  busy.value = true;
  try {
    const data = await defClassroomStudentService.ImportRoster({ id, file_url: url.value, checksum: result.value.checksum });
    ElMessage.success(t("manager.classroom.imported", { count: data.created_count }));
    result.value = undefined;
    if (roomId.value === id) await router.push({ name: "ClassroomRoster", query: { classroom_id: id } });
  } finally {
    busy.value = false;
  }
}
</script>
<style scoped lang="scss">
.import {
  display: flex;
  flex-direction: column;
  overflow: auto;
  gap: 16px;
  padding: 20px;
}
</style>
