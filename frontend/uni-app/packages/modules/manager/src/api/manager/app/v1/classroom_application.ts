import type { ClassroomApplicationService } from '../../../../rpc/manager/app/v1/classroom_application'
import { service } from '../../../request'

/** 本人家校申请移动端接口。 */
export const defClassroomApplicationService = service<ClassroomApplicationService>()({
  ApplyClassroom: 'POST /v1/app/classroom/invite/apply',
  PageMyClassroomApplications: 'GET /v1/app/classroom/applications',
  WithdrawClassroomApplication: 'POST /v1/app/classroom/applications/{id}/withdraw',
})
