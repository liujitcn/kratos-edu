import type { PracticePlanService } from '../../../../rpc/manager/app/v1/practice_plan'
import { service } from '../../../request'

/** 练习计划移动端接口。 */
export const defPracticePlanService = service<PracticePlanService>()({
  CreatePracticePlan: 'POST /v1/app/practice/plans',
  PagePracticePlans: 'GET /v1/app/practice/plans',
  UpdatePracticePlan: 'PUT /v1/app/practice/plans/{id}',
})
