<template>
  <el-dialog
    v-model="visible"
    append-to-body
    destroy-on-close
    width="min(840px, 95%)"
    :title="t('manager.teaching.preview')"
    @closed="content = undefined"
  >
    <article v-if="content" ref="page">
      <h2>{{ content.title }}</h2>
      <p>{{ content.instructions }}</p>
      <table v-if="content.recipients?.length" style="width: 100%; border-collapse: collapse" border="1" cellpadding="8">
        <thead>
          <tr>
            <th>{{ t("manager.teaching.no") }}</th>
            <th>{{ t("manager.teaching.student") }}</th>
            <th>{{ t("manager.teaching.receipt") }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="r in content.recipients" :key="r.id">
            <td>{{ r.student_no }}</td>
            <td>{{ r.name }}</td>
            <td>{{ options("receipt")[r.status - 1]?.label }}</td>
          </tr>
        </tbody>
      </table>
      <section v-for="item in content.items" :key="item.seq" style="break-inside: avoid; margin: 22px 0 48px">
        <p v-if="item.material">{{ item.material }}</p>
        <b>{{ item.seq }}. {{ item.stem }} ({{ points(item.max_score) }})</b>
        <p v-for="o in item.options" :key="o.id">{{ o.id }}. {{ o.content }}</p>
        <p v-if="item.answer_key.length">{{ t("manager.teaching.key") }} {{ item.answer_key.join(" / ") }}</p>
        <p v-if="item.rubric">{{ item.rubric }}</p>
        <p v-if="item.explanation">{{ item.explanation }}</p>
      </section>
    </article>
    <template #footer
      ><el-button type="primary" :icon="Printer" @click="print">{{ t("manager.teaching.print") }}</el-button></template
    >
  </el-dialog>
</template>
<script setup lang="ts">
import { defExamPaperService } from "@manager/admin-module/api/manager/admin/v1/exam_paper";
import { defHomeworkTaskService } from "@manager/admin-module/api/manager/admin/v1/homework_task";
import { Printer } from "@element-plus/icons-vue";
import { ref } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import type { PrintHomeworkResponse } from "@manager/admin-module/rpc/manager/admin/v1/homework_task";
import { options, points } from "../common";
const visible = ref(false);
const content = ref<Partial<PrintHomeworkResponse>>();
const page = ref<HTMLElement>();
/** 每次打开打印预览都单独请求，答案、空白卷和名单分开。 */
async function open(id: string, paper: boolean, with_answers = false, roster_only = false) {
  content.value = paper
    ? await defExamPaperService.PrintPaper({ id, with_answers })
    : await defHomeworkTaskService.PrintHomework({ id, with_answers, roster_only });
  visible.value = true;
}
/** 复制已转义的打印区域，避免将教师工作台一并打印。 */
function print() {
  if (!page.value) return;
  const target = window.open("", "_blank");
  if (!target) return;
  target.opener = null;
  target.document.title = content.value?.title ?? "";
  target.document.body.append(page.value.cloneNode(true));
  target.print();
  target.close();
}
defineExpose({ open });
</script>
