import type { AnswerAttachmentService } from '../../../../rpc/manager/app/v1/answer_attachment'
import { service } from '../../../request'

/** 作业照片移动端接口。 */
export const defAnswerAttachmentService = service<AnswerAttachmentService>()({
  SubmitHomeworkPhotos: 'POST /v1/app/homework/recipients/{id}/photos',
})
