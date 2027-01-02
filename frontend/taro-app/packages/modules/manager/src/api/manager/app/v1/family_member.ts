import type { FamilyMemberService } from '../../../../rpc/manager/app/v1/family_member'
import { service } from '../../../request'

/** 家庭成员移动端接口。 */
export const defFamilyMemberService = service<FamilyMemberService>()({
  RemoveFamilyMember: 'POST /v1/app/family/{id}/remove',
  LeaveFamily: 'POST /v1/app/family/{id}/leave',
})
