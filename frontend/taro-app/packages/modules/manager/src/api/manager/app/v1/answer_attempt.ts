import type { AnswerAttemptService } from '../../../../rpc/manager/app/v1/answer_attempt'
import { service } from '../../../request'

/** 学生答卷移动端接口。 */
export const defAnswerAttemptService = service<AnswerAttemptService>()({
  StartAttempt: 'POST /v1/app/answer/attempts',
  SubmitAttempt: 'POST /v1/app/answer/attempts/{id}/submit',
  GetAttemptFeedback: 'GET /v1/app/answer/attempts/{id}/feedback',
})
