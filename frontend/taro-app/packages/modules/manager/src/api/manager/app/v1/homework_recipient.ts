import type { HomeworkRecipientService } from '../../../../rpc/manager/app/v1/homework_recipient'
import { service } from '../../../request'

/** 学生作业移动端接口。 */
export const defHomeworkRecipientService = service<HomeworkRecipientService>()({
  PageChildHomework: 'GET /v1/app/homework',
  GetChildHomework: 'GET /v1/app/homework/recipients/{id}',
})
