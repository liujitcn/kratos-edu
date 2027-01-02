<template>
  <div class="card import">
    <el-form label-position="top" :disabled="busy">
      <el-row :gutter="16">
        <el-col :span="12"
          ><el-form-item :label="t('manager.question.bank')" required
            ><el-select
              v-model="form.bank_id"
              :placeholder="t('common.placeholder.select')"
              filterable
              @change="form.point_ids = []"
              ><el-option v-for="b in writable" :key="b.id" :value="b.id" :label="b.name" /></el-select></el-form-item
        ></el-col>
        <el-col :span="12"
          ><el-form-item :label="t('manager.catalog.grade')" required
            ><el-select v-model="form.grade_id" :placeholder="t('common.placeholder.select')"
              ><el-option v-for="g in grades" :key="g.id" :value="g.id" :label="g.name" /></el-select></el-form-item
        ></el-col>
      </el-row>
      <el-tabs v-model="mode">
        <el-tab-pane v-if="BUTTONS.importQuestions" name="file" :label="t('manager.question.file')">
          <el-space wrap>
            <el-button :icon="icons.download" @click="download">{{ t("manager.classroom.sample") }}</el-button>
            <el-text type="info">{{ t("manager.question.hint") }}</el-text>
          </el-space>
          <el-form-item :label="t('manager.question.pointList')">
            <el-select v-model="pointLookup" filterable
              ><el-option v-for="p in pointsFor(form.bank_id)" :key="p.id" :value="p.id" :label="p.id + ' · ' + p.name"
            /></el-select>
          </el-form-item>
          <el-upload
            drag
            :auto-upload="false"
            :show-file-list="false"
            :disabled="busy || !ready"
            accept=".csv,.xlsx"
            :on-change="checkFile"
          >
            <el-icon :size="32"><component :is="icons.upload" /></el-icon>
            <div>{{ ready ? t("manager.classroom.upload") : t("manager.question.choose") }}</div>
          </el-upload>
          <template v-if="preview">
            <el-space wrap class="summary">
              <el-tag>{{ filename }}</el-tag>
              <el-text>{{
                t("manager.question.importSummary", { valid: preview.count, errors: preview.errors.length })
              }}</el-text>
              <el-button type="primary" :disabled="!!preview.errors.length || !preview.count" :loading="busy" @click="submit">{{
                t("manager.classroom.confirmImport")
              }}</el-button>
            </el-space>
            <el-table v-if="preview.errors.length" :data="preview.errors" border max-height="280">
              <el-table-column prop="row" :label="t('manager.classroom.row')" width="80" />
              <el-table-column prop="field" :label="t('manager.question.field')" width="180" />
              <el-table-column prop="reason" :label="t('manager.classroom.check')" />
            </el-table>
          </template>
        </el-tab-pane>
        <el-tab-pane v-if="BUTTONS.generateQuestionDrafts" name="ai" :label="t('manager.question.ai')">
          <el-form-item :label="t('manager.question.points')" required
            ><el-select v-model="form.point_ids" multiple filterable
              ><el-option v-for="p in pointsFor(form.bank_id)" :key="p.id" :value="p.id" :label="p.name" /></el-select
          ></el-form-item>
          <el-row :gutter="16">
            <el-col :span="8"
              ><el-form-item :label="t('manager.question.kind')"><el-select v-model="form.kind" :options="kinds" /></el-form-item
            ></el-col>
            <el-col :span="8"
              ><el-form-item :label="t('manager.question.difficulty')"><el-rate v-model="form.difficulty" /></el-form-item
            ></el-col>
            <el-col :span="8"
              ><el-form-item :label="t('manager.question.count')"
                ><el-input-number v-model="form.count" :min="1" :max="20" /></el-form-item
            ></el-col>
          </el-row>
          <el-form-item :label="t('manager.question.instruction')"
            ><el-input v-model="form.instruction" type="textarea" maxlength="4096" :rows="4"
          /></el-form-item>
          <el-button type="primary" :loading="busy" :disabled="!ready || !form.point_ids.length" @click="generate">{{
            t("manager.question.generate")
          }}</el-button>
        </el-tab-pane>
      </el-tabs>
    </el-form>
    <el-progress v-if="busy" indeterminate :percentage="100" :show-text="false" />
    <template v-if="results.length">
      <el-divider content-position="left">{{ t("manager.question.proof") }}</el-divider>
      <el-table :data="results" border>
        <el-table-column prop="stem" :label="t('manager.question.stem')" />
        <el-table-column :label="t('manager.question.stage')" width="155"
          ><template #default="{ row }">{{ stages[row.version_status - 1]?.label }}</template></el-table-column
        >
        <el-table-column :label="t('common.field.operation')" width="130"
          ><template #default="{ row }"
            ><el-button v-if="BUTTONS.saveQuestionDraft" link type="primary" :icon="icons.edit" @click="editor?.open(row.id)">{{
              t("common.action.edit")
            }}</el-button></template
          ></el-table-column
        >
      </el-table>
    </template>
    <QuestionEditor ref="editor" @saved="update" />
  </div>
</template>
<script setup lang="ts">
import { defQuestionItemService } from "@manager/admin-module/api/manager/admin/v1/question_item";
import { ref, computed, reactive, watch } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import { useAuthButtons } from "@liujitcn/kratos-admin-core/auth";
import { defFileService } from "@liujitcn/kratos-admin-core/api/base/v1/file";
import type { UploadFile } from "element-plus";
import {
  GenerateQuestionDraftsRequest,
  type ImportQuestionsResponse,
  type QuestionSummary
} from "@manager/admin-module/rpc/manager/admin/v1/question_item";
import { useQuestionCatalog, kinds, stages } from "../shared";
import QuestionEditor from "../components/QuestionEditor.vue";
defineOptions({ name: "QuestionImport", inheritAttrs: false });
const { BUTTONS } = useAuthButtons();
const { writable, grades, pointsFor } = useQuestionCatalog();
const form = reactive({
  ...GenerateQuestionDraftsRequest.fromJSON({ kind: 1, difficulty: 3, count: 3 }),
  bank_id: "",
  grade_id: ""
});
const ready = computed(() => !!form.bank_id && !!form.grade_id);
const pointLookup = ref("");
const mode = ref(BUTTONS.value.importQuestions ? "file" : "ai");
const busy = ref(false),
  filename = ref(""),
  url = ref(""),
  requestId = ref("");
const icons = { download: Download, upload: Document, edit: EditPen };
const results = ref<QuestionSummary[]>([]);
const preview = ref<ImportQuestionsResponse>();
const editor = ref<InstanceType<typeof QuestionEditor>>();
watch(
  () => [form.bank_id, form.grade_id],
  () => {
    preview.value = undefined;
    results.value = [];
    url.value = "";
    pointLookup.value = "";
  }
);
/** 按服务端固定列顺序下载当前语言的题目模板。 */
function download() {
  const file = URL.createObjectURL(new Blob(["\uFEFF", t("manager.question.csvHeader"), "\r\n"], { type: "text/csv;charset=utf-8" }));
  const anchor = document.createElement("a");
  anchor.href = file;
  anchor.download = "questions.csv";
  anchor.click();
  URL.revokeObjectURL(file);
}
/** 确认时携带预检的文件摘要与同一批次编号。 */
async function importFile(check_only: boolean) {
  const res = await defQuestionItemService.ImportQuestions({
    file_url: url.value,
    request_id: requestId.value,
    bank_id: form.bank_id,
    grade_id: form.grade_id,
    check_only,
    digest: preview.value?.digest ?? ""
  });
  preview.value = res;
  if (res.items.length) {
    results.value = res.items;
    preview.value = undefined;
  }
}
/** 每次换文件都丢弃上次的校验结果。 */
async function checkFile(file: UploadFile) {
  if (!file.raw || busy.value || !ready.value) return;
  busy.value = true;
  preview.value = undefined;
  results.value = [];
  try {
    url.value = (await defFileService.UploadFile(file.raw, "edu-questions")).url;
    requestId.value = crypto.randomUUID();
    filename.value = file.name;
    await importFile(true);
  } finally {
    busy.value = false;
  }
}
/** 将整批通过校验的行导入为草稿。 */
async function submit() {
  if (busy.value || !ready.value || !preview.value || preview.value.errors.length) return;
  busy.value = true;
  try {
    await importFile(false);
  } finally {
    busy.value = false;
  }
}
/** 模型返回的题目需逐题复核。 */
async function generate() {
  if (busy.value || !ready.value || !form.point_ids.length) return;
  busy.value = true;
  try {
    results.value = (await defQuestionItemService.GenerateQuestionDrafts({ ...form, request_id: crypto.randomUUID() })).items;
  } finally {
    busy.value = false;
  }
}
/** 更新已校对行的题面和状态。 */
async function update(id: string) {
  const fresh = await defQuestionItemService.GetQuestion({ id });
  const index = results.value.findIndex(x => x.id === id);
  if (fresh.question && index >= 0) results.value[index] = fresh.question;
}
</script>
<style scoped lang="scss">
.import {
  height: 100%;
  overflow: auto;
  padding: 20px;
}
.summary {
  margin: 14px 0;
}
</style>
