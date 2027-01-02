import type { StudentModeSessionService } from '../../../../rpc/manager/app/v1/student_mode_session'
import { service } from '../../../request'

/** 学生模式移动端接口。 */
export const defStudentModeSessionService = service<StudentModeSessionService>()({
  OpenStudyMode: 'POST /v1/app/student/mode/open',
  GetStudyMode: 'GET /v1/app/student/mode',
  EndStudyMode: 'POST /v1/app/student/mode/end',
})
