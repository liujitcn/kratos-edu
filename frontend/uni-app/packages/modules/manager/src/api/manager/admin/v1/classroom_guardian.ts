import type { ClassroomGuardianService } from '../../../../rpc/manager/admin/v1/classroom_guardian'
import { service } from '../../../request'

/** 家长关联移动端接口。 */
export const defClassroomGuardianService = service<ClassroomGuardianService>()({
  ListClassroomGuardians: 'GET /v1/admin/classroom/roster/{id}/guardians',
  RevokeClassroomGuardian: 'POST /v1/admin/classroom/guardians/{id}/revoke',
})
