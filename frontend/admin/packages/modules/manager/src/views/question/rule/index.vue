<template>
  <div class="table-box">
    <ProTable ref="table" row-key="id" :columns="columns" :header-actions="actions" :request-api="requestRuleTable" />
    <ProDialog
      v-model="visible"
      :title="t('manager.question.rule')"
      width="min(680px, 95%)"
      :confirm-loading="busy"
      destroy-on-close
      @confirm="save(false)"
      @closed="reset"
    >
      <el-form :model="form" label-position="top" :disabled="busy">
        <el-form-item :label="t('manager.question.ruleName')" required
          ><el-input v-model="form.name" maxlength="64"
        /></el-form-item>
        <el-row :gutter="16">
          <el-col :span="12"
            ><el-form-item :label="t('manager.question.bank')" required
              ><el-select
                v-model="form.bank_id"
                :placeholder="t('common.placeholder.select')"
                filterable
                :disabled="!!form.id"
                @change="form.point_id = ''"
                ><el-option v-for="b in writable" :key="b.id" :label="b.name" :value="b.id" /></el-select></el-form-item
          ></el-col>
          <el-col :span="12"
            ><el-form-item :label="t('manager.catalog.grade')" required
              ><el-select v-model="form.grade_id" :placeholder="t('common.placeholder.select')"
                ><el-option v-for="g in grades" :key="g.id" :label="g.name" :value="g.id" /></el-select></el-form-item
          ></el-col>
          <el-col :span="12"
            ><el-form-item :label="t('manager.question.points')" required
              ><el-select v-model="form.point_id" :placeholder="t('common.placeholder.select')" filterable
                ><el-option
                  v-for="p in pointsFor(form.bank_id)"
                  :key="p.id"
                  :label="p.name"
                  :value="p.id" /></el-select></el-form-item
          ></el-col>
          <el-col :span="12"
            ><el-form-item :label="t('manager.question.kind')"><el-select v-model="form.kind" :options="kinds" /></el-form-item
          ></el-col>
          <el-col :span="12"
            ><el-form-item :label="t('manager.question.operator')"
              ><el-radio-group v-model="parameters.operator"
                ><el-radio-button v-for="op in ['+', '-', '×', '÷']" :key="op" :value="op">{{
                  op
                }}</el-radio-button></el-radio-group
              ></el-form-item
            ></el-col
          >
          <el-col :span="12"
            ><el-form-item :label="t('manager.question.difficulty')"><el-rate v-model="parameters.difficulty" /></el-form-item
          ></el-col>
        </el-row>
        <el-form-item :label="t('manager.question.range')"
          ><el-space wrap
            ><el-input-number v-model="parameters.minimum" :min="0" :max="9999" :precision="0" />–<el-input-number
              v-model="parameters.maximum"
              :min="parameters.minimum + 1"
              :max="10000"
              :precision="0" /></el-space
        ></el-form-item>
        <el-form-item :label="t('manager.question.template')">
          <el-input v-model="parameters.template" maxlength="512" placeholder="{a} {op} {b}">
            <template #append>
              <el-button :loading="busy" @click="save(true)">{{ t("manager.question.preview") }}</el-button>
            </template>
          </el-input>
        </el-form-item>
        <el-form-item :label="t('common.field.status')"
          ><el-switch v-model="form.enabled" :active-text="t('common.status.enabled')"
        /></el-form-item>
      </el-form>
      <el-alert v-if="sample" type="success" :title="sample.stem" :closable="false">
        <div v-for="o in sample.options" :key="o.id">{{ o.id }}. {{ o.content }}</div>
        <strong>{{ t("manager.question.answer") }} · {{ sample.answer_key.join(" / ") }}</strong>
        <div>{{ sample.explanation }}</div>
      </el-alert>
    </ProDialog>
  </div>
</template>
<script setup lang="ts">
import { defQuestionRuleService } from "@manager/admin-module/api/manager/admin/v1/question_rule";
import { ref, reactive, computed, watch } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import { useAuthButtons } from "@liujitcn/kratos-admin-core/auth";
import ProDialog from "@liujitcn/kratos-admin-core/components/Dialog/ProDialog.vue";
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import type { ColumnProps, HeaderActionProps, ProTableInstance } from "@liujitcn/kratos-admin-core/components/ProTable/interface";
import { buildPageRequest } from "@liujitcn/kratos-admin-core/table";
import {
  SaveQuestionRuleRequest,
  RuleParameters,
  type PageQuestionRulesRequest,
  type QuestionRule
} from "@manager/admin-module/rpc/manager/admin/v1/question_rule";
import { type VersionDetail } from "@manager/admin-module/rpc/manager/admin/v1/question_item";
import { kinds, useQuestionCatalog } from "../shared";
defineOptions({ name: "QuestionRule", inheritAttrs: false });
const { BUTTONS } = useAuthButtons();
const { bankOptions, writable, grades, points, pointsFor, reload } = useQuestionCatalog();
const table = ref<ProTableInstance>();
const visible = ref(false),
  busy = ref(false);
const sample = ref<VersionDetail>();
const emptyForm = { ...SaveQuestionRuleRequest.fromJSON({ kind: 4, enabled: true }), bank_id: "", grade_id: "", point_id: "" };
const form = reactive({ ...emptyForm });
const parameters = reactive(RuleParameters.fromJSON({}));
watch([form, parameters], () => {
  sample.value = undefined;
});
const columns = computed<ColumnProps[]>(() => [
  { prop: "name", label: t("manager.question.ruleName"), minWidth: 145 },
  { prop: "bank_id", label: t("manager.question.bank"), enum: bankOptions.value, minWidth: 130, search: { el: "select" } },
  {
    prop: "grade_id",
    label: t("manager.catalog.grade"),
    enum: grades.value.map(x => ({ value: x.id, label: x.name })),
    minWidth: 105,
    search: { el: "select" }
  },
  {
    prop: "point_id",
    label: t("manager.question.points"),
    enum: points.value.map(x => ({ value: x.id, label: x.name })),
    minWidth: 135,
    search: { el: "select" }
  },
  { prop: "kind", label: t("manager.question.kind"), enum: kinds.value, minWidth: 95 },
  {
    prop: "parameters",
    label: t("manager.question.range"),
    minWidth: 125,
    render: ({ row }) => row.parameters.minimum + " – " + row.parameters.maximum + " · " + row.parameters.operator
  },
  {
    prop: "enabled",
    label: t("common.field.status"),
    tag: true,
    enum: [
      { value: true, label: t("common.status.enabled"), tag_type: "success" },
      { value: false, label: t("common.status.disabled"), tag_type: "info" }
    ],
    minWidth: 105,
    search: { el: "select" }
  },
  {
    prop: "operation",
    label: t("common.field.operation"),
    cellType: "actions",
    actions: [
      {
        label: t("common.action.edit"),
        link: true,
        icon: EditPen,
        type: "primary",
        hidden: ({ row }) => !BUTTONS.value.saveQuestionRule || !row.writable,
        onClick: ({ row }) => open(row as QuestionRule)
      }
    ]
  }
]);
const actions = computed<HeaderActionProps[]>(() => [
  {
    label: t("manager.question.newRule"),
    icon: Plus,
    type: "primary",
    hidden: () => !BUTTONS.value.saveQuestionRule,
    onClick: () => open()
  }
]);
/** 查询有权选用的出题规则。 */
async function requestRuleTable(params: PageQuestionRulesRequest) {
  const result = await defQuestionRuleService.PageQuestionRules(buildPageRequest(params));
  return { data: { list: result.items, total: result.total } };
}
/** 更新可用目录并复制规则参数，避免修改原行。 */
async function open(row?: QuestionRule) {
  await reload();
  Object.assign(form, row ? SaveQuestionRuleRequest.fromJSON(row) : emptyForm);
  Object.assign(
    parameters,
    RuleParameters.fromJSON(
      row?.parameters ?? { minimum: 0, maximum: 100, operator: "+", difficulty: 3, template: "{a} {op} {b}" }
    )
  );
  visible.value = true;
}
/** 丢弃上次试算结果和参数。 */
function reset() {
  sample.value = undefined;
  Object.assign(form, emptyForm);
  Object.assign(parameters, RuleParameters.fromJSON({}));
}
/** 预览与正式保存使用相同的参数校验和随机出题逻辑。 */
async function save(preview_only: boolean) {
  if (busy.value) return;
  if (!form.name || !form.bank_id || !form.grade_id || !form.point_id) {
    ElMessage.warning(t("manager.question.required"));
    return;
  }
  busy.value = true;
  try {
    const result = await defQuestionRuleService.SaveQuestionRule({ ...form, parameters, preview_only });
    if (preview_only) {
      sample.value = result.example;
      return;
    }
    visible.value = false;
    ElMessage.success(t("common.message.save_success"));
    table.value?.getTableList();
  } finally {
    busy.value = false;
  }
}
</script>
