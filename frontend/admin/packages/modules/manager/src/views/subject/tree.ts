import { computed } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import type { ProFormField, ProFormOption } from "@liujitcn/kratos-admin-core/components/ProForm/interface";
import { buildPageRequest } from "@liujitcn/kratos-admin-core/table";
import type { Chapter } from "@manager/admin-module/rpc/manager/admin/v1/subject_chapter";
import type { Textbook } from "@manager/admin-module/rpc/manager/admin/v1/subject_textbook";

/** 教材章节和知识点共用的层级信息。 */
type CatalogNode = Pick<Chapter, "id" | "parent_id" | "name" | "enabled">;

/** 仅在树表展示时追加子节点，保存时使用原始记录。 */
type TreeRow<T> = T & { children: TreeRow<T>[] };

/** 教学目录按关键词、状态和页码筛选。 */
export interface TreeSearch {
  keyword?: string;
  enabled?: boolean;
  page_num?: number;
  page_size?: number;
}

/** 目录状态在列表和表单中共用。 */
export const statusOptions = computed(() => [
  { label: t("common.status.enabled"), value: true, tag_type: "success" },
  { label: t("common.status.disabled"), value: false, tag_type: "info" }
]);

/** 教材同名时以版本和册次区分。 */
export function textbookLabel(book: Textbook) {
  return [book.name, book.edition, book.volume].join(" · ");
}

/** 按接口给出的排序组装树，缺失父节点时保留记录供维护。 */
function catalogTree<T extends CatalogNode>(items: T[]): TreeRow<T>[] {
  const nodes = new Map<string, TreeRow<T>>();
  for (const item of items) nodes.set(item.id, { ...item, children: [] });
  const roots: TreeRow<T>[] = [];
  for (const node of nodes.values()) {
    const parent = nodes.get(node.parent_id);
    if (parent) parent.children.push(node);
    else roots.push(node);
  }
  return roots;
}

/** 保留命中节点的上级路径，按根节点分页，避免同一分支跨页。 */
export function treeTable<T extends CatalogNode>(items: T[], params: TreeSearch, labels: (item: T) => string[]) {
  const { page_num, page_size, enabled, keyword } = buildPageRequest(params);
  const search = keyword?.toLowerCase();
  /** 先筛选子树再判断是否保留上级路径。 */
  function matches(item: TreeRow<T>): boolean {
    item.children = item.children.filter(matches);
    if (item.children.length) return true;
    if (typeof enabled === "boolean" && item.enabled !== enabled) return false;
    return !search || [item.name, ...labels(item)].some(label => label.toLowerCase().includes(search));
  }
  const rows = catalogTree(items).filter(matches);
  const start = (page_num - 1) * page_size;
  return { data: { list: rows.slice(start, start + page_size), total: rows.length } };
}

/** 父节点排除当前节点及其整棵子树，启用时要求父链全部启用。 */
export function parentField(items: CatalogNode[], id: string | undefined, enabled: boolean): ProFormField {
  /** 沿父链传递禁用状态，保留历史选项的名称回显。 */
  function options(nodes: TreeRow<CatalogNode>[], blocked = false): ProFormOption[] {
    return nodes
      .filter(node => node.id !== id)
      .map(node => {
        const disabled = blocked || (enabled && !node.enabled);
        return { value: node.id, label: node.name, disabled, children: options(node.children, disabled) };
      });
  }
  return {
    prop: "parent_id",
    label: t("manager.catalog.parent"),
    component: "tree-select",
    options: [{ value: "0", label: t("manager.catalog.root"), children: options(catalogTree(items)) }],
    props: { filterable: true, checkStrictly: true, renderAfterExpand: false, defaultExpandAll: true, style: { width: "100%" } }
  };
}

/** 按契约的长度上限校验目录名称、版本和编码。 */
export function textField(prop: string, label: string, max: number): ProFormField {
  return {
    prop,
    label,
    component: "input",
    props: { maxlength: max, placeholder: t("common.validation.required_input", { field: label }) },
    rules: [
      { required: true, whitespace: true, message: t("common.validation.required_input", { field: label }), trigger: "blur" }
    ]
  };
}

/** 目录选择器，编辑时锁定所属学科、年级或教材。 */
export function selectField(
  prop: string,
  label: string,
  options: ProFormOption[],
  disabled: boolean,
  onChange?: () => void
): ProFormField {
  return {
    prop,
    label,
    component: "select",
    options,
    props: { filterable: true, disabled, onChange },
    rules: [{ required: true, message: t("common.validation.required_select", { field: label }), trigger: "change" }]
  };
}

/** 章节和知识点显示顺序及启用状态。 */
export const nodeFields = computed<ProFormField[]>(() => [
  {
    prop: "sort_no",
    label: t("common.field.sort"),
    component: "input-number",
    props: { min: 0, max: 2147483647, precision: 0, controlsPosition: "right", style: { width: "100%" } },
    rules: [{ required: true, type: "number", min: 0, message: t("manager.catalog.sort_required"), trigger: "blur" }]
  },
  { prop: "enabled", label: t("common.field.status"), component: "radio-group", options: statusOptions.value }
]);
