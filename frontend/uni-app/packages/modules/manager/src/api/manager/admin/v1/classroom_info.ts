import type { ClassroomInfoService } from '../../../../rpc/manager/admin/v1/classroom_info'
import { service } from '../../../request'

/** 班级信息移动端接口。 */
export const defClassroomInfoService = service<ClassroomInfoService>()({
  PageClassroomInfo: 'GET /v1/admin/classroom/info',
  CreateClassroomInfo: 'POST /v1/admin/classroom/info',
  GetClassroomInfo: 'GET /v1/admin/classroom/info/{id}',
  UpdateClassroomInfo: 'PUT /v1/admin/classroom/info/{id}',
  DissolveClassroomInfo: 'POST /v1/admin/classroom/info/{id}/dissolve',
})
