import type { AnswerAttemptService } from '../../../../rpc/manager/admin/v1/answer_attempt'
import { service } from '../../../request'

/** 答卷登记移动端接口。 */
export const defAnswerAttemptService = service<AnswerAttemptService>()({
  RecordPaperBatch: 'POST /v1/admin/answer/paper',
  PageGradingQueue: 'GET /v1/admin/answer/grading',
  GetGradingSheet: 'GET /v1/admin/answer/grading/{id}',
})
