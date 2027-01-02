import type { AnswerItemService } from '../../../../rpc/manager/app/v1/answer_item'
import { service } from '../../../request'

/** 逐题作答移动端接口。 */
export const defAnswerItemService = service<AnswerItemService>()({
  SaveResponse: 'PUT /v1/app/answer/attempts/{id}/items/{seq}',
  ExplainItem: 'POST /v1/app/answer/attempts/{id}/items/{seq}/explain',
})
