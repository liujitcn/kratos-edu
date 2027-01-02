import { t } from "@liujitcn/kratos-admin-core";
import { NotificationServiceImpl } from "@liujitcn/kratos-admin-system/api/base/v1/notification";
import type {
  GetNotificationRequest,
  ListNotificationCategoriesRequest,
  Notification,
  NotificationDetail,
  PageNotificationRequest
} from "@liujitcn/kratos-admin-system/rpc/base/v1/notification";
import source from "../../../locales/zh-CN.json";

const categoryKeys = new Map(
  Object.entries(source)
    .filter(([key]) => key.startsWith("manager.notice.category."))
    .map(([key, name]) => [name, key])
);

/** 只翻译底座预置分类，保留管理员自定义名称。 */
function categoryName(name: string) {
  const key = categoryKeys.get(name);
  return key ? t(key) : name;
}

/** 旧教育通知存储了固定中文，其他来源和自定义标题按原样交给底座解析。 */
function noticeTitle(item: Notification | NotificationDetail) {
  return item.action_target === "EDU_DETAIL" && item.title === source["manager.notice.taskTitle"]
    ? t("manager.notice.taskTitle")
    : item.title;
}

/** 使用底座请求，在读取消息时按当前语言展示，支持已打开的页面切换语言。 */
class EducationNotificationService extends NotificationServiceImpl {
  /** 本地化消息列表和铃铛的标题与分类。 */
  override async PageNotification(request: PageNotificationRequest) {
    const result = await super.PageNotification(request);
    result.notifications = result.notifications.map(item => ({
      ...item,
      get title() {
        return noticeTitle(item);
      },
      get category_name() {
        return categoryName(item.category_name);
      }
    }));
    return result;
  }

  /** 保持筛选项与列表展示的分类一致。 */
  override async ListNotificationCategories(request: ListNotificationCategoriesRequest) {
    const result = await super.ListNotificationCategories(request);
    result.categories = (result.categories ?? []).map(item => ({
      ...item,
      get name() {
        return categoryName(item.name);
      }
    }));
    return result;
  }

  /** 仅处理固定教育模板，不改写其他通知正文。 */
  override async GetNotification(request: GetNotificationRequest) {
    const item = await super.GetNotification(request);
    return {
      ...item,
      get title() {
        return noticeTitle(item);
      },
      get category_name() {
        return categoryName(item.category_name);
      },
      get content() {
        return item.action_target === "EDU_DETAIL" && item.content === source["manager.notice.taskContent"]
          ? t("manager.notice.taskContent")
          : item.content;
      }
    };
  }
}

/** 教育端站内信服务。 */
export const defNotificationService = new EducationNotificationService();
