import type { ClassroomStudentService } from '../../../../rpc/manager/admin/v1/classroom_student'
import { service } from '../../../request'

/** 班级学生移动端接口。 */
export const defClassroomStudentService = service<ClassroomStudentService>()({
  PageRoster: 'GET /v1/admin/classroom/{id}/roster',
  AddRosterStudent: 'POST /v1/admin/classroom/{id}/roster',
  UpdateRosterStudent: 'PUT /v1/admin/classroom/roster/{id}',
  TransferOut: 'POST /v1/admin/classroom/roster/{id}/transfer',
})
