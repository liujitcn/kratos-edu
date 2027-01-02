import type { ExamSessionService } from '../../../../rpc/manager/admin/v1/exam_session'
import { service } from '../../../request'

/** 考试场次移动端接口。 */
export const defExamSessionService = service<ExamSessionService>()({
  PageExams: 'GET /v1/admin/exam/sessions',
  GetExam: 'GET /v1/admin/exam/sessions/{id}',
  ReleaseExam: 'PUT /v1/admin/exam/sessions/{id}/release',
})
