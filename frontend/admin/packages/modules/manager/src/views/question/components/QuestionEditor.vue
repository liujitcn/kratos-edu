<template>
  <ProDrawer
    v-model="visible"
    :title="t('manager.question.edit')"
    size="min(720px, 100%)"
    destroy-on-close
    :close-on-click-modal="false"
    @closed="reset"
  >
    <el-form :model="form" label-position="top" :disabled="saving">
      <el-row :gutter="16">
        <el-col :span="14"
          ><el-form-item :label="t('manager.question.bank')" required>
            <el-select
              v-model="form.bank_id"
              :placeholder="t('common.placeholder.select')"
              filterable
              :disabled="!!form.id"
              @change="form.point_ids = []"
            >
              <el-option v-for="b in writable" :key="b.id" :label="b.name" :value="b.id" /> </el-select></el-form-item
        ></el-col>
        <el-col :span="10"
          ><el-form-item :label="t('manager.catalog.grade')" required>
            <el-select v-model="form.grade_id" :placeholder="t('common.placeholder.select')" :disabled="!!form.id">
              <el-option v-for="g in grades" :key="g.id" :label="g.name" :value="g.id" /> </el-select></el-form-item
        ></el-col>
      </el-row>
      <el-form-item :label="t('manager.question.points')" required>
        <el-select v-model="form.point_ids" filterable multiple>
          <el-option v-for="p in pointsFor(form.bank_id)" :key="p.id" :label="p.name" :value="p.id" /> </el-select
      ></el-form-item>
      <el-row :gutter="16">
        <el-col :span="14"
          ><el-form-item :label="t('manager.question.kind')"
            ><el-select v-model="form.kind" :options="kinds" @change="changeKind" /></el-form-item
        ></el-col>
        <el-col :span="10"
          ><el-form-item :label="t('manager.question.difficulty')"><el-rate v-model="form.difficulty" /></el-form-item
        ></el-col>
      </el-row>
      <el-form-item :label="t('manager.question.material')"
        ><el-input v-model="form.material" type="textarea" :maxlength="12000"
      /></el-form-item>
      <el-form-item :label="t('manager.question.stem')" required
        ><el-input v-model="form.stem" type="textarea" :rows="3" :maxlength="12000"
      /></el-form-item>
      <el-form-item v-if="form.kind <= 2" :label="t('manager.question.options')" required>
        <div v-for="(opt, index) in form.options" :key="opt.id" class="option">
          <el-input v-model="opt.content"
            ><template #prepend>{{ opt.id }}</template></el-input
          >
          <el-button :icon="icons.remove" :disabled="form.options.length <= 2" @click="removeOption(index)" />
        </div>
        <el-button :icon="icons.add" :disabled="form.options.length >= 26" @click="addOption">{{
          t("manager.question.addOption")
        }}</el-button>
      </el-form-item>
      <el-form-item :label="t('manager.question.answer')" required>
        <el-checkbox-group v-if="form.kind === 2" v-model="form.answer_key"
          ><el-checkbox v-for="opt in form.options" :key="opt.id" :value="opt.id">{{ opt.id }}</el-checkbox></el-checkbox-group
        >
        <el-radio-group v-else-if="form.kind === 1" v-model="form.answer_key[0]"
          ><el-radio v-for="opt in form.options" :key="opt.id" :value="opt.id">{{ opt.id }}</el-radio></el-radio-group
        >
        <el-radio-group v-else-if="form.kind === 3" v-model="form.answer_key[0]"
          ><el-radio value="true">{{ t("manager.question.true") }}</el-radio
          ><el-radio value="false">{{ t("manager.question.false") }}</el-radio></el-radio-group
        >
        <el-input v-else v-model="answers" :placeholder="t('manager.question.separator')" type="textarea" />
      </el-form-item>
      <el-form-item :label="t('manager.question.explanation')"
        ><el-input v-model="form.explanation" type="textarea" :maxlength="12000"
      /></el-form-item>
      <el-form-item :label="t('manager.question.rubric')" :required="form.kind === 5"
        ><el-input v-model="form.rubric" type="textarea" :maxlength="4096"
      /></el-form-item>
    </el-form>
    <template #footer>
      <el-button :disabled="saving" @click="visible = false">{{ t("common.action.cancel") }}</el-button>
      <el-button :loading="saving" @click="save(false)">{{ t("manager.question.saveDraft") }}</el-button>
      <el-button type="primary" :loading="saving" @click="save(true)">{{ t("manager.question.submit") }}</el-button>
    </template>
  </ProDrawer>
</template>
<script setup lang="ts">
import { defQuestionItemService } from "@manager/admin-module/api/manager/admin/v1/question_item";
import { ref, reactive, computed } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import ProDrawer from "@liujitcn/kratos-admin-core/components/Dialog/ProDrawer.vue";
import { SaveQuestionDraftRequest, type VersionDetail } from "@manager/admin-module/rpc/manager/admin/v1/question_item";
import { kinds, useQuestionCatalog } from "../shared";
const emit = defineEmits<{ saved: [id: string] }>();
const { writable, grades, pointsFor, reload } = useQuestionCatalog();
const visible = ref(false),
  saving = ref(false);
const icons = { add: Plus, remove: Delete };
const form = reactive(createForm());
const answers = computed({
  get: () => form.answer_key.join("|"),
  set: (value: string) => {
    form.answer_key = value.split("|");
  }
});
/** 回填指定历史版本的内容，同时以最新修订号提交新版本。 */
async function open(id?: string, version?: VersionDetail, bank?: string) {
  await reload();
  if (id) {
    const data = await defQuestionItemService.GetQuestion({ id });
    if (!data.question?.writable || !data.version) return;
    const { bank_id, grade_id, revision } = data.question;
    Object.assign(form, SaveQuestionDraftRequest.fromJSON({ ...(version ?? data.version), id, bank_id, grade_id, revision }));
  } else {
    Object.assign(form, createForm(writable.value.find(item => item.id === bank)?.id));
    changeKind();
  }
  visible.value = true;
}
/** 关闭时忘记题目及作答内容。 */
function reset() {
  Object.assign(form, createForm());
}
/** 为题目表单初始化未选中的关联字段和独立的答案列表。 */
function createForm(bank_id = "") {
  return { ...SaveQuestionDraftRequest.fromJSON({ kind: 1, difficulty: 3 }), bank_id, grade_id: "" };
}
/** 切换题型时清理不再匹配的选项和答案。 */
function changeKind() {
  form.answer_key = [];
  form.options =
    form.kind <= 2
      ? [
          { id: "A", content: "" },
          { id: "B", content: "" }
        ]
      : [];
}
/** 删除选项时同步移除答案引用，保留其他选项标识。 */
function removeOption(index: number) {
  const [removed] = form.options.splice(index, 1);
  form.answer_key = form.answer_key.filter(id => id !== removed.id);
}
/** 选择未占用的选项编号。 */
function addOption() {
  const id = Array.from("ABCDEFGHIJKLMNOPQRSTUVWXYZ").find(letter => !form.options.some(x => x.id === letter));
  if (id) form.options.push({ id, content: "" });
}
/** 草稿和送审都创建独立版本。 */
async function save(submit_review: boolean) {
  if (saving.value) return;
  if (
    !form.bank_id ||
    !form.grade_id ||
    !form.point_ids.length ||
    !form.stem ||
    !form.answer_key.length ||
    form.answer_key.some(x => !x) ||
    form.options.some(x => !x.content) ||
    (form.kind === 5 && !form.rubric)
  ) {
    ElMessage.warning(t("manager.question.required"));
    return;
  }
  saving.value = true;
  try {
    const result = await defQuestionItemService.SaveQuestionDraft({ ...form, submit_review, request_id: crypto.randomUUID() });
    ElMessage.success(t("common.message.save_success"));
    visible.value = false;
    if (result.question) emit("saved", result.question.id);
  } finally {
    saving.value = false;
  }
}
defineExpose({ open });
</script>
<style scoped lang="scss">
.option {
  display: flex;
  width: 100%;
  gap: 8px;
  margin-bottom: 8px;
}
</style>
