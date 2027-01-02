import type { HomeworkRecipientService } from '../../../../rpc/manager/admin/v1/homework_recipient'
import { service } from '../../../request'

/** 作业接收移动端接口。 */
export const defHomeworkRecipientService = service<HomeworkRecipientService>()({
  PageRecipients: 'GET /v1/admin/homework/{id}/recipients',
  RemindRecipients: 'POST /v1/admin/homework/{id}/remind',
  ReturnHomework: 'POST /v1/admin/homework/recipients/{id}/return',
  CheckCorrection: 'POST /v1/admin/homework/recipients/{id}/check',
})
