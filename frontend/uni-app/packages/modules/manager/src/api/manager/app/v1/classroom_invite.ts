import type { ClassroomInviteService } from '../../../../rpc/manager/app/v1/classroom_invite'
import { service } from '../../../request'

/** 班级邀请移动端接口。 */
export const defClassroomInviteService = service<ClassroomInviteService>()({
  PreviewClassroomInvite: 'POST /v1/app/classroom/invite/preview',
})
