import type { FamilyApplicationService } from '../../../../rpc/manager/app/v1/family_application'
import { service } from '../../../request'

/** 家庭申请移动端接口。 */
export const defFamilyApplicationService = service<FamilyApplicationService>()({
  ApplyFamily: 'POST /v1/app/family/invite/apply',
  PageFamilyApplications: 'GET /v1/app/family/applications',
  ReviewFamilyApplication: 'POST /v1/app/family/applications/{id}/review',
  WithdrawFamilyApplication: 'POST /v1/app/family/applications/{id}/withdraw',
})
