import type { ExamCandidateService } from '../../../../rpc/manager/app/v1/exam_candidate'
import { service } from '../../../request'

/** 学生考试移动端接口。 */
export const defExamCandidateService = service<ExamCandidateService>()({
  PageChildExams: 'GET /v1/app/exam',
  GetExamFeedback: 'GET /v1/app/exam/candidates/{id}',
})
