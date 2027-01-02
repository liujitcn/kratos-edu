import type { ClassroomGuardianService } from '../../../../rpc/manager/app/v1/classroom_guardian'
import { service } from '../../../request'

/** 家长授权移动端接口。 */
export const defClassroomGuardianService = service<ClassroomGuardianService>()({
  UnlinkClassroom: 'POST /v1/app/classroom/links/{id}/unlink',
})
