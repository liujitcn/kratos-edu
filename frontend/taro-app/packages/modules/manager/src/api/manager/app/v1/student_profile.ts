import type { StudentProfileService } from '../../../../rpc/manager/app/v1/student_profile'
import { service } from '../../../request'

/** 学生档案移动端接口。 */
export const defStudentProfileService = service<StudentProfileService>()({
  ListChildren: 'GET /v1/app/student',
  CreateChild: 'POST /v1/app/student',
  GetChild: 'GET /v1/app/student/{id}',
  UpdateChild: 'PUT /v1/app/student/{id}',
  ArchiveChild: 'POST /v1/app/student/{id}/archive',
})
