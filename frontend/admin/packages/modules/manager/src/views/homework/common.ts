import { defClassroomInfoService } from "@manager/admin-module/api/manager/admin/v1/classroom_info";
import { defExamSessionService } from "@manager/admin-module/api/manager/admin/v1/exam_session";
import { defHomeworkTaskService } from "@manager/admin-module/api/manager/admin/v1/homework_task";
import { defSubjectInfoService } from "@manager/admin-module/api/manager/admin/v1/subject_info";
import { computed, onMounted, ref } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import type { ClassroomInfo } from "@manager/admin-module/rpc/manager/admin/v1/classroom_info";
import type { GetTeachingCatalogResponse } from "@manager/admin-module/rpc/manager/admin/v1/subject_info";
import type { Homework } from "@manager/admin-module/rpc/manager/admin/v1/homework_task";
import type { ExamSession } from "@manager/admin-module/rpc/manager/admin/v1/exam_session";
import { selectionId } from "../selection";

/** 读取完整的权限内候选项，避免班级或名单仅取第一页。 */
export async function loadPages<T>(fetchPage: (n: number) => Promise<{ items: T[]; total: string | number }>) {
  const all: T[] = [];
  for (let n = 1; ; n++) {
    const { items, total } = await fetchPage(n);
    all.push(...items);
    if (!items.length || all.length >= Number(total)) return all;
  }
}

/** 读取班级及教学目录，表单仅允许选择有效任教范围。 */
export function useTeaching() {
  const rooms = ref<ClassroomInfo[]>([]);
  const catalog = ref<GetTeachingCatalogResponse>();
  const ready = ref(false);
  const classes = computed(() => rooms.value.map(r => ({ label: r.name, value: r.id })));
  const subjects = computed(() =>
    (catalog.value?.subjects ?? []).filter(s => s.enabled).map(s => ({ label: s.name, value: s.id }))
  );
  const grades = computed(() => (catalog.value?.grades ?? []).filter(g => g.enabled).map(g => ({ label: g.name, value: g.id })));
  onMounted(async () => {
    try {
      [rooms.value, catalog.value] = await Promise.all([
        loadPages(n => defClassroomInfoService.PageClassroomInfo({ keyword: "", status: 1, page_num: n, page_size: 100 })),
        defSubjectInfoService.GetTeachingCatalog({})
      ]);
    } finally {
      ready.value = true;
    }
  });
  return { classes, rooms, catalog, subjects, grades, ready };
}

/** 从列表入口保留目标任务，独立访问时默认首项。 */
export function useTasks(exam: boolean) {
  const route = useRoute();
  const entryId = selectionId((exam ? route.query.session_id : route.query.homework_id) ?? route.query.id);
  const id = ref("");
  const filter = { classroom_id: selectionId(route.query.classroom_id), subject_id: selectionId(route.query.subject_id) };
  const tasks = ref<(Homework | ExamSession)[]>([]);
  const ready = ref(false);
  const current = computed(() => tasks.value.find(x => x.id === id.value));
  /** 刷新当前有权处理的已发布任务。 */
  async function refresh() {
    try {
      const rows = exam
        ? await loadPages(n => defExamSessionService.PageExams({ ...filter, page_num: n, page_size: 100 }))
        : await loadPages(n => defHomeworkTaskService.PageHomework({ ...filter, page_num: n, page_size: 100 }));
      tasks.value = rows.filter(x => x.status !== 1);
      if (!current.value) id.value = tasks.value.find(task => task.id === entryId)?.id ?? tasks.value[0]?.id ?? "";
    } finally {
      ready.value = true;
    }
  }
  onMounted(refresh);
  return { id, current, tasks, refresh, ready };
}

/** 从任务结果打开班级学情，日期与服务端的 UTC 统计口径一致。 */
export function reportTaskQuery(task: Homework | ExamSession): Record<string, string> {
  const exam = "mode" in task;
  const timestamp = Date.parse(exam ? task.starts_at : task.due_at);
  const day = Number.isFinite(timestamp) ? new Date(timestamp).toISOString().slice(0, 10) : "";
  return {
    classroom_id: task.classroom_id,
    subject_id: task.subject_id,
    target_kind: exam ? "2" : "1",
    target_id: task.id,
    ...(day ? { start_date: day, end_date: day } : {})
  };
}

/** 避免传递过长或跨重试变化的请求编号。 */
export function requestId() {
  return globalThis.crypto.randomUUID();
}

/** 分值在界面按分显示，在接口按百分之一分传递。 */
export function points(value?: number) {
  return value === undefined ? "—" : String(value / 100);
}

/** 将教学状态码映射为当前语言下的显示文本。 */
export function options(
  group: "home" | "receipt" | "paper" | "exam" | "candidate" | "mode" | "channel" | "attempt" | "verdict" | "kind"
) {
  const keys = {
    home: ["draft", "published", "closed", "archived"],
    receipt: ["waiting", "recheck", "pending", "resubmit", "correcting", "done", "cancelled"],
    paper: ["draft", "frozen"],
    exam: ["draft", "upcoming", "ongoing", "ended"],
    candidate: ["await", "answering", "submitted", "graded", "absent", "cancelled"],
    mode: ["paperMode", "online"],
    channel: ["online", "photo", "familyPaper", "teacherPaper"],
    attempt: ["answering", "waiting", "graded", "voided"],
    verdict: ["right", "wrong", "partial", "waiting"],
    kind: ["single", "multi", "judge", "blank", "essay"]
  };
  return keys[group].map((key, i) => ({ value: i + 1, label: t("manager.teaching." + key) }));
}

/** 任务时间使用浏览器本地时区。 */
export function dateText(value?: string) {
  return value ? new Date(value).toLocaleString() : "—";
}
