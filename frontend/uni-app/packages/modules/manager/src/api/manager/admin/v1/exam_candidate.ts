import type { ExamCandidateService } from '../../../../rpc/manager/admin/v1/exam_candidate'
import { service } from '../../../request'

/** 考生资格移动端接口。 */
export const defExamCandidateService = service<ExamCandidateService>()({
  PageCandidates: 'GET /v1/admin/exam/sessions/{id}/candidates',
})
