import type { PracticeSessionService } from '../../../../rpc/manager/app/v1/practice_session'
import { service } from '../../../request'

/** 练习题单移动端接口。 */
export const defPracticeSessionService = service<PracticeSessionService>()({
  GetPracticeSession: 'GET /v1/app/practice/sessions/{id}',
  PrintPractice: 'POST /v1/app/practice/sessions/{id}/print',
  RecordPracticeResult: 'POST /v1/app/practice/sessions/{id}/result',
})
