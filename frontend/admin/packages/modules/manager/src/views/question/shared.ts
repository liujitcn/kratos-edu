import { defQuestionBankService } from "@manager/admin-module/api/manager/admin/v1/question_bank";
import { defSubjectInfoService } from "@manager/admin-module/api/manager/admin/v1/subject_info";
import { computed, onMounted, ref } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import type { GetTeachingCatalogResponse } from "@manager/admin-module/rpc/manager/admin/v1/subject_info";
import type { QuestionBank } from "@manager/admin-module/rpc/manager/admin/v1/question_bank";

/** 题型、来源、审核状态的枚举值与契约保持一致。 */
export const kinds = computed(() =>
  [
    t("manager.question.single"),
    t("manager.question.multi"),
    t("manager.question.boolean"),
    t("manager.question.blank"),
    t("manager.question.subjective")
  ].map((label, index) => ({ label, value: index + 1 }))
);
/** 题目版本的生命周期。 */
export const stages = computed(() =>
  [
    t("manager.question.draft"),
    t("manager.question.pending"),
    t("manager.question.approved"),
    t("manager.question.returned")
  ].map((label, index) => ({ label, value: index + 1 }))
);
/** 题目难度范围。 */
export const levels = [1, 2, 3, 4, 5].map(value => ({ label: String(value), value }));
/** 题库选项及学科关联目录，写操作仅提供本人可维护的启用项。 */
export function useQuestionCatalog(includeBanks = true) {
  const catalog = ref<GetTeachingCatalogResponse>();
  const banks = ref<QuestionBank[]>([]);
  const bankOptions = computed(() => banks.value.map(x => ({ value: x.id, label: x.name })));
  const writable = computed(() => banks.value.filter(x => x.writable && x.status === 1));
  const grades = computed(() => (catalog.value?.grades ?? []).filter(x => x.enabled));
  const subjects = computed(() => (catalog.value?.subjects ?? []).filter(x => x.enabled));
  const points = computed(() => (catalog.value?.points ?? []).filter(x => x.enabled));
  /** 知识点跟随题库学科切换。 */
  function pointsFor(id: string) {
    const subject = banks.value.find(x => x.id === id)?.subject_id;
    return points.value.filter(x => x.subject_id === subject);
  }
  /** 分页获取全部可访问的题库，避免只显示第一页。 */
  async function reload() {
    catalog.value = await defSubjectInfoService.GetTeachingCatalog({});
    if (!includeBanks) return;
    const list: QuestionBank[] = [];
    for (let page_num = 1; ; page_num++) {
      const res = await defQuestionBankService.PageQuestionBanks({ keyword: "", page_size: 100, page_num });
      list.push(...res.items);
      if (!res.items.length || list.length >= res.total) break;
    }
    banks.value = list;
  }
  onMounted(reload);
  return { catalog, grades, subjects, points, pointsFor, writable, bankOptions, reload };
}
