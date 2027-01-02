<template>
  <div class="table-box">
    <ProTable ref="table" row-key="id" :columns="columns" :header-actions="actions" :request-api="requestPapersTable" />
    <PrintSheet ref="preview" />
    <el-dialog v-model="visible" :title="detail?.paper?.title" width="min(820px,94%)">
      <el-descriptions :column="2" border>
        <el-descriptions-item :label="t('manager.teaching.total')">{{ points(detail?.paper?.total_score) }}</el-descriptions-item>
        <el-descriptions-item :label="t('manager.teaching.usedBy')">{{
          detail?.session_ids.join(", ") || "—"
        }}</el-descriptions-item>
      </el-descriptions>
      <el-table :data="detail?.items" border
        ><el-table-column prop="seq" width="65" :label="t('manager.teaching.seq')" /><el-table-column
          prop="stem"
          :label="t('manager.teaching.stem')"
        /><el-table-column width="108" :label="t('manager.teaching.kind')"
          ><template #default="{ row }">{{ options("kind")[row.kind - 1]?.label }}</template></el-table-column
        ><el-table-column width="99" :label="t('manager.teaching.points')"
          ><template #default="{ row }">{{ points(row.max_score) }}</template></el-table-column
        ></el-table
      >
    </el-dialog>
  </div>
</template>
<script setup lang="ts">
import { defExamPaperService } from "@manager/admin-module/api/manager/admin/v1/exam_paper";
import { Printer } from "@element-plus/icons-vue";
import { computed, ref } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import { useAuthButtons } from "@liujitcn/kratos-admin-core/auth";
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import type { ColumnProps, HeaderActionProps, ProTableInstance } from "@liujitcn/kratos-admin-core/components/ProTable/interface";
import { buildPageRequest } from "@liujitcn/kratos-admin-core/table";
import type { PagePapersRequest, GetPaperResponse } from "@manager/admin-module/rpc/manager/admin/v1/exam_paper";
import { options, points, useTeaching } from "../../homework/common";
import PrintSheet from "../../homework/components/PrintSheet.vue";
defineOptions({ name: "ExamPaper", inheritAttrs: false });
const { BUTTONS } = useAuthButtons();
const router = useRouter();
const { grades, subjects } = useTeaching();
const visible = ref(false);
const table = ref<ProTableInstance>();
const preview = ref<InstanceType<typeof PrintSheet>>();
const detail = ref<GetPaperResponse>();
const actions = computed<HeaderActionProps[]>(() => [
  {
    label: t("manager.teaching.compose"),
    icon: CirclePlus,
    type: "primary",
    hidden: () => !BUTTONS.value.savePaper,
    onClick: () => {
      void router.push({ name: "ExamCompose" });
    }
  }
]);
const columns = computed<ColumnProps[]>(() => [
  { prop: "title", label: t("manager.teaching.paper"), minWidth: 180 },
  { prop: "grade_id", label: t("manager.teaching.grade"), minWidth: 95, enum: grades.value, search: { el: "select" } },
  { prop: "subject_id", label: t("manager.teaching.subject"), minWidth: 95, enum: subjects.value, search: { el: "select" } },
  { prop: "item_count", label: t("manager.teaching.items"), minWidth: 76 },
  { prop: "total_score", label: t("manager.teaching.total"), render: ({ row }) => points(row.total_score), minWidth: 80 },
  { prop: "status", label: t("common.field.status"), enum: options("paper"), tag: true, search: { el: "select" }, minWidth: 108 },
  {
    prop: "operation",
    label: t("common.field.operation"),
    cellType: "actions",
    minWidth: 365,
    actions: [
      { label: t("common.action.detail"), icon: View, type: "primary", link: true, onClick: ({ row }) => show(row.id) },
      {
        label: t("common.action.edit"),
        icon: EditPen,
        type: "primary",
        link: true,
        hidden: ({ row }) => row.status !== 1 || !BUTTONS.value.savePaper,
        onClick: ({ row }) => {
          void router.push({ name: "ExamCompose", query: { id: row.id } });
        }
      },
      {
        label: t("manager.teaching.copy"),
        icon: CopyDocument,
        type: "primary",
        link: true,
        hidden: () => !BUTTONS.value.savePaper,
        onClick: ({ row }) => {
          void router.push({ name: "ExamCompose", query: { id: row.id, copy: "1" } });
        }
      },
      {
        label: t("manager.teaching.print"),
        icon: Printer,
        type: "primary",
        link: true,
        hidden: () => !BUTTONS.value.printPaper,
        onClick: ({ row }) => preview.value?.open(row.id, true)
      },
      {
        label: t("manager.teaching.key"),
        icon: Tickets,
        type: "primary",
        link: true,
        hidden: () => !BUTTONS.value.printPaper,
        onClick: ({ row }) => preview.value?.open(row.id, true, true)
      }
    ]
  }
]);
/** 按年级、学科与冻结状态查询试卷。 */
async function requestPapersTable(params: PagePapersRequest) {
  const { items, total } = await defExamPaperService.PagePapers(buildPageRequest(params));
  return { data: { list: items, total: Number(total) } };
}
/** 展示试卷题型、分值和引用场次。 */
async function show(id: string) {
  detail.value = await defExamPaperService.GetPaper({ id });
  visible.value = true;
}
</script>
