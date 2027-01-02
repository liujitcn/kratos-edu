import type { FamilyInviteService } from '../../../../rpc/manager/app/v1/family_invite'
import { service } from '../../../request'

/** 家庭邀请移动端接口。 */
export const defFamilyInviteService = service<FamilyInviteService>()({
  GetFamilyInviteQr: 'POST /v1/app/family/{id}/qr',
  StopFamilyInvite: 'POST /v1/app/family/{id}/qr/stop',
  PreviewFamilyInvite: 'POST /v1/app/family/invite/preview',
})
