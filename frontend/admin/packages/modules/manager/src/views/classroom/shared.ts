import { defClassroomInfoService } from "@manager/admin-module/api/manager/admin/v1/classroom_info";
import { defClassroomStudentService } from "@manager/admin-module/api/manager/admin/v1/classroom_student";
import { defSubjectInfoService } from "@manager/admin-module/api/manager/admin/v1/subject_info";
import { computed, onMounted, ref } from "vue";
import { confirmAction, handleConfirmDismissal } from "@liujitcn/kratos-admin-core/utils";
import type { ClassroomCampus, ClassroomInfo } from "@manager/admin-module/rpc/manager/admin/v1/classroom_info";
import type { RosterStudent } from "@manager/admin-module/rpc/manager/admin/v1/classroom_student";
import { selectionId } from "../selection";

/** 加载可选教学目录，停用项保留名称用于历史回显。 */
export function useClassroomCatalog() {
  const subjects = ref<Array<{ label: string; value: string; disabled: boolean }>>([]);
  const grades = ref<Array<{ label: string; value: string; disabled: boolean }>>([]);
  onMounted(async () => {
    const result = await defSubjectInfoService.GetTeachingCatalog({});
    subjects.value = result.subjects.map(x => ({ value: x.id, label: x.name, disabled: !x.enabled }));
    grades.value = result.grades.map(x => ({ value: x.id, label: x.name, disabled: !x.enabled }));
  });
  /** 显示邀请快照或任教记录的实际学科名称。 */
  function subjectText(ids: string[]) {
    return ids.map(id => subjects.value.find(x => x.value === id)?.label ?? id).join(" / ");
  }
  return { subjects, grades, subjectText };
}

/** 从底座树节点键提取校区编号，学校节点和清空筛选均表示全校。 */
export function classroomCampusId(scope?: string) {
  const [type, , projectId] = scope?.split(":") ?? [];
  return type === "project" ? selectionId(projectId) : undefined;
}

/** 只从本人获准的班级中恢复当前班级，并按所选校区缩小候选范围。 */
export function useClassroom() {
  const route = useRoute();
  const records = ref<ClassroomInfo[]>([]);
  const campuses = ref<ClassroomCampus[]>([]);
  const campusSelection = ref<string>();
  const rooms = computed(() => {
    const projectId = classroomCampusId(campusSelection.value);
    return projectId ? records.value.filter(item => item.project_id === projectId) : records.value;
  });
  const roomId = ref("");
  const ready = ref(false);
  const room = computed(() => rooms.value.find(item => item.id === roomId.value));
  const manager = computed(() => room.value?.role === 1 || !!room.value?.is_head_teacher);
  const campusScope = computed({
    get: () => campusSelection.value,
    set: changeCampus
  });

  /** 校区切换后保留仍在范围内的班级，否则选中首个可用班级。 */
  function changeCampus(scope?: string) {
    campusSelection.value = scope;
    if (!room.value) roomId.value = rooms.value[0]?.id ?? "";
  }

  /** 建班、移交和离开后重新获取权限，不复用旧身份。 */
  async function reload() {
    const items: ClassroomInfo[] = [];
    let page_num = 1;
    for (;;) {
      const result = await defClassroomInfoService.PageClassroomInfo({
        page_num, page_size: 100, status: 1, keyword: "", include_campuses: page_num === 1
      });
      if (page_num === 1) campuses.value = result.campuses;
      items.push(...result.items);
      if (!result.items.length || items.length >= Number(result.total)) break;
      page_num++;
    }
    const selected = ready.value ? roomId.value : String(route.query.classroom_id ?? "");
    records.value = items;
    roomId.value = rooms.value.find(item => item.id === selected)?.id ?? rooms.value[0]?.id ?? "";
    ready.value = true;
  }

  onMounted(reload);
  return { room, roomId, rooms, allRooms: records, campuses, campusScope, ready, manager, reload };
}

/** 加载本班在读学生供人工核对，重名时一并展示编号。 */
export async function loadEnrolled(classroomId: string) {
  const rows: RosterStudent[] = [];
  let page_num = 1;
  for (;;) {
    const result = await defClassroomStudentService.PageRoster({
      id: classroomId,
      display_name: "",
      roster_no: "",
      status: 1,
      page_num,
      page_size: 100
    });
    rows.push(...result.items);
    if (!result.items.length || rows.length >= Number(result.total)) return rows;
    page_num++;
  }
}

/** 同一按钮确认后再发起操作，取消不触发请求。 */
export async function confirmed(message: string, title: string) {
  return !!(await confirmAction(message, { title }).catch(handleConfirmDismissal));
}
