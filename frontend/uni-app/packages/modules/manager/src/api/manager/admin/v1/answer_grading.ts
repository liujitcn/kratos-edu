import type { AnswerGradingService } from '../../../../rpc/manager/admin/v1/answer_grading'
import { service } from '../../../request'

/** 答卷评分移动端接口。 */
export const defAnswerGradingService = service<AnswerGradingService>()({
  SuggestGrading: 'POST /v1/admin/answer/grading/{id}/suggest',
  GradeAttempt: 'POST /v1/admin/answer/grading/{id}/grade',
  RegradeAttempt: 'POST /v1/admin/answer/grading/{id}/regrade',
})
