import type { ClassroomMemberService } from '../../../../rpc/manager/admin/v1/classroom_member'
import { service } from '../../../request'

/** 班级成员移动端接口。 */
export const defClassroomMemberService = service<ClassroomMemberService>()({
  RemoveTeacher: 'POST /v1/admin/classroom/info/{id}/remove',
  LeaveClassroomInfo: 'POST /v1/admin/classroom/info/{id}/leave',
})
