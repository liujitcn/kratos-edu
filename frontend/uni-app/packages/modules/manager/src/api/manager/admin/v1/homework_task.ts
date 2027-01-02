import type { HomeworkTaskService } from '../../../../rpc/manager/admin/v1/homework_task'
import { service } from '../../../request'

/** 作业任务移动端接口。 */
export const defHomeworkTaskService = service<HomeworkTaskService>()({
  PageHomework: 'GET /v1/admin/homework',
  GetHomework: 'GET /v1/admin/homework/{id}',
  ReleaseHomework: 'PUT /v1/admin/homework/{id}/release',
})
