import type { ClassroomTeacherSubjectService } from '../../../../rpc/manager/admin/v1/classroom_teacher_subject'
import { service } from '../../../request'

/** 老师任教学科移动端接口。 */
export const defClassroomTeacherSubjectService = service<ClassroomTeacherSubjectService>()({
  SetTeacherSubjects: 'PUT /v1/admin/classroom/info/{id}/subjects',
})
