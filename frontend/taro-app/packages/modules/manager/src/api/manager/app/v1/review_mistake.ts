import type { ReviewMistakeService } from '../../../../rpc/manager/app/v1/review_mistake'
import { service } from '../../../request'

/** 错题移动端接口。 */
export const defReviewMistakeService = service<ReviewMistakeService>()({
  PageMistakes: 'GET /v1/app/review/mistakes',
  GetMistake: 'GET /v1/app/review/mistakes/{id}',
  SetMistakeCause: 'PUT /v1/app/review/mistakes/{id}/cause',
})
