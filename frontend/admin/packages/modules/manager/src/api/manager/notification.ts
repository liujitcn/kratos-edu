/** 教育消息限于教师可访问的两类业务，路由注册及记录归属由目标页再次检查。 */
export function resolveEducationNotification(params?: string): { name: string; query: Record<string, string> } | undefined {
  if (!params) return;
  let action: unknown;
  try {
    action = JSON.parse(params);
  } catch {
    return;
  }
  if (!action || typeof action !== "object" || !("target_kind" in action) || !("target_id" in action)) return;
  const id = action.target_id;
  if (!validID(id)) return;
  if (action.target_kind === "answer_attempt") return { name: "AnswerGrading", query: { attempt_id: id } };
  if (action.target_kind === "classroom_application" && "classroom_id" in action && validID(action.classroom_id)) {
    return { name: "ClassroomApplications", query: { classroom_id: action.classroom_id, application_id: id } };
  }
}

/** 按正 int64 十进制字符串校验，避免转换为 JS 数字丢失精度。 */
function validID(id: unknown): id is string {
  return typeof id === "string" && /^[1-9]\d{0,18}$/.test(id) && BigInt(id) <= 9223372036854775807n;
}
