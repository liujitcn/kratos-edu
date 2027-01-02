import type { FamilyGroupService } from '../../../../rpc/manager/app/v1/family_group'
import { service } from '../../../request'

/** 家庭移动端接口。 */
export const defFamilyGroupService = service<FamilyGroupService>()({
  GetCurrentFamily: 'GET /v1/app/family',
  CreateFamily: 'POST /v1/app/family',
  GetFamily: 'GET /v1/app/family/{id}',
  UpdateFamily: 'PUT /v1/app/family/{id}',
  DissolveFamily: 'POST /v1/app/family/{id}/dissolve',
})
