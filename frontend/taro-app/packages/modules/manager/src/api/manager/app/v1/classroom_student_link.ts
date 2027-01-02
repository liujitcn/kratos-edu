import type { ClassroomStudentLinkService } from '../../../../rpc/manager/app/v1/classroom_student_link'
import { service } from '../../../request'

/** 学生班级关联移动端接口。 */
export const defClassroomStudentLinkService = service<ClassroomStudentLinkService>()({
  ListChildClassrooms: 'GET /v1/app/classroom/links',
})
