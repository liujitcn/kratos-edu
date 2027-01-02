import type { FamilyGuardianService } from '../../../../rpc/manager/app/v1/family_guardian'
import { service } from '../../../request'

/** 监护授权移动端接口。 */
export const defFamilyGuardianService = service<FamilyGuardianService>()({
  SetGuardianChildren: 'PUT /v1/app/family/{id}/guardian',
})
