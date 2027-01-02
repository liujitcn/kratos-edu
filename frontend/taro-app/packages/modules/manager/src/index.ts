import { defineKratosTaroModule } from '@liujitcn/kratos-taro-app-core'
import { managerPages } from './pages'
import { LOCALE_MESSAGES } from './locales/generated'

/** manager 业务模块。 */
export const managerModule = defineKratosTaroModule({
  name: '@manager/taro-app-module',
  pages: managerPages,
  views: {
    HOME: 'pages/index/index',
    APP_REPORT: 'pages/education/work',
    APP_ANALYTIC: 'pages/education/learn',
    EDU_DETAIL: 'pagesMember/education/detail',
    EDU_STUDY: 'pagesMember/education/study',
    PROFILE_HOME: 'pages/my/my',
    MESSAGE_INBOX: 'pagesMember/message/index',
    MESSAGE_DETAIL: 'pagesMember/message/detail',
  },
  messages: LOCALE_MESSAGES,
})
