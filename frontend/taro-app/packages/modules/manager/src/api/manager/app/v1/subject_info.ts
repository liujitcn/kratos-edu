import type { SubjectInfoService } from '../../../../rpc/manager/app/v1/subject_info'
import { service } from '../../../request'

/** 学习目录移动端接口。 */
export const defSubjectInfoService = service<SubjectInfoService>()({
  GetStudyCatalog: 'GET /v1/app/subject/catalog',
})
