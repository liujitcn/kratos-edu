import type { ReviewPlanService } from '../../../../rpc/manager/app/v1/review_plan'
import { service } from '../../../request'

/** 复习计划移动端接口。 */
export const defReviewPlanService = service<ReviewPlanService>()({
  ListDueReviews: 'GET /v1/app/review/due',
})
