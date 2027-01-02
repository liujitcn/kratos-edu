import type { InboxService } from '../../../views/teacher/contracts'
import { service } from '../../request'

/** 使用底座站内信，教育批量已读仅提交本次可见的投递编号。 */
export const defNotificationService = service<InboxService>()({
  PageNotification: 'GET /v1/base/notification',
  ListNotificationCategories: 'GET /v1/base/notification/categories',
  GetNotification: 'GET /v1/base/notification/{id}',
  MarkNotificationRead: 'PUT /v1/base/notification/read',
  ArchiveNotification: 'PUT /v1/base/notification/{id}/archive',
  RestoreNotification: 'PUT /v1/base/notification/{id}/restore',
  DeleteNotification: 'DELETE /v1/base/notification/{id}',
})
