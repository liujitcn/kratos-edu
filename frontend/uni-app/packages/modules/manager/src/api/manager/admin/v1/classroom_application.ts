import type { ClassroomApplicationService } from '../../../../rpc/manager/admin/v1/classroom_application'
import { service } from '../../../request'

/** 家校申请移动端接口。 */
export const defClassroomApplicationService = service<ClassroomApplicationService>()({
  PageClassroomApplications: 'GET /v1/admin/classroom/{id}/applications',
  ReviewClassroomApplications: 'POST /v1/admin/classroom/{id}/applications/review',
})
