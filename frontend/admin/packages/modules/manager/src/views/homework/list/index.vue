<template>
  <div class="table-box">
    <ProTable ref="table" row-key="id" :columns="columns" :header-actions="actions" :request-api="requestHomeworkTable" />
  </div>
</template>
<script setup lang="ts">
import { defHomeworkTaskService } from "@manager/admin-module/api/manager/admin/v1/homework_task";
import { FolderChecked } from "@element-plus/icons-vue";
import { ref, computed } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import { useAuthButtons } from "@liujitcn/kratos-admin-core/auth";
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import type { ColumnProps, HeaderActionProps, ProTableInstance } from "@liujitcn/kratos-admin-core/components/ProTable/interface";
import { buildPageRequest } from "@liujitcn/kratos-admin-core/table";
import type { PageHomeworkRequest, Homework } from "@manager/admin-module/rpc/manager/admin/v1/homework_task";
import { options, requestId, useTeaching } from "../common";
defineOptions({ name: "HomeworkList", inheritAttrs: false });
const { BUTTONS } = useAuthButtons();
const router = useRouter();
const { classes, subjects } = useTeaching();
const table = ref<ProTableInstance>();
const actions = computed<HeaderActionProps[]>(() => [
  {
    label: t("manager.teaching.assign"),
    icon: CirclePlus,
    type: "primary",
    hidden: () => !BUTTONS.value.saveHomework,
    onClick: () => {
      void router.push({ name: "HomeworkEdit" });
    }
  }
]);
const columns = computed<ColumnProps[]>(() => [
  { prop: "title", label: t("manager.teaching.homework"), minWidth: 180 },
  { prop: "classroom_id", label: t("manager.teaching.room"), minWidth: 115, enum: classes.value, search: { el: "select" } },
  { prop: "subject_id", label: t("manager.teaching.subject"), minWidth: 90, enum: subjects.value, search: { el: "select" } },
  {
    prop: "due_at",
    label: t("manager.teaching.due"),
    cellType: "datetime",
    minWidth: 170,
    search: { key: "date", el: "date-picker", props: { type: "date", valueFormat: "YYYY-MM-DD" } }
  },
  {
    prop: "submitted_count",
    label: t("manager.teaching.submission"),
    render: ({ row }) => row.submitted_count + " / " + row.recipient_count,
    minWidth: 90
  },
  { prop: "graded_count", label: t("manager.teaching.graded"), minWidth: 80 },
  { prop: "correction_count", label: t("manager.teaching.correcting"), minWidth: 90 },
  { prop: "status", label: t("common.field.status"), enum: options("home"), tag: true, search: { el: "select" }, minWidth: 106 },
  {
    prop: "operation",
    label: t("common.field.operation"),
    cellType: "actions",
    minWidth: 250,
    actions: [
      {
        label: t("common.action.edit"),
        icon: EditPen,
        link: true,
        type: "primary",
        hidden: ({ row }) => row.status !== 1 || !BUTTONS.value.saveHomework,
        onClick: ({ row }) => {
          void router.push({ name: "HomeworkEdit", query: { id: row.id } });
        }
      },
      {
        label: t("common.action.detail"),
        icon: View,
        link: true,
        type: "primary",
        hidden: ({ row }) => row.status === 1,
        onClick: ({ row }) => {
          void router.push({ name: "HomeworkDetail", query: { id: row.id } });
        }
      },
      {
        label: t("manager.teaching.stop"),
        icon: SwitchButton,
        link: true,
        type: "warning",
        hidden: ({ row }) => row.status !== 2 || !BUTTONS.value.closeHomework,
        onClick: ({ row }) => close(row as Homework, false)
      },
      {
        label: t("manager.teaching.archive"),
        icon: FolderChecked,
        link: true,
        type: "primary",
        hidden: ({ row }) => ![2, 3].includes(row.status) || !BUTTONS.value.closeHomework,
        onClick: ({ row }) => close(row as Homework, true)
      }
    ]
  }
]);
/** 读取服务器已授权的作业分页。 */
async function requestHomeworkTable(params: PageHomeworkRequest) {
  const { items, total } = await defHomeworkTaskService.PageHomework(buildPageRequest(params));
  return { data: { list: items, total: Number(total) } };
}
/** 确认停止收取或归档，展示未完成人数。 */
async function close(row: Homework, archive: boolean) {
  await ElMessageBox.confirm(
    archive ? row.title : t("manager.teaching.stopConfirm", { title: row.title }),
    archive ? t("manager.teaching.archive") : t("manager.teaching.stop")
  );
  const result = await defHomeworkTaskService.CloseHomework({
    id: row.id,
    revision: row.revision,
    archive,
    request_id: requestId()
  });
  ElMessage.success(t("manager.teaching.unfinished", { count: result.unfinished_count }));
  await table.value?.getTableList();
}
</script>
