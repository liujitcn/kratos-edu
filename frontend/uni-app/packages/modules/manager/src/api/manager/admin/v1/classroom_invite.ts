import type { ClassroomInviteService } from '../../../../rpc/manager/admin/v1/classroom_invite'
import { service } from '../../../request'

/** 班级邀请移动端接口。 */
export const defClassroomInviteService = service<ClassroomInviteService>()({
  GetClassroomInviteQr: 'POST /v1/admin/classroom/{id}/qr',
  StopClassroomInvite: 'POST /v1/admin/classroom/{id}/qr/stop',
})
