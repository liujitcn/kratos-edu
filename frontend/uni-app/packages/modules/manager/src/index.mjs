import { defineKratosAppModule } from '@liujitcn/kratos-uni-app-core/module'
import { LOCALE_MESSAGES } from './locales/generated.mjs'

/** manager 业务模块，注册本地页面与语言资源。 */
export default defineKratosAppModule({
  name: '@manager/uni-app-module',
  pages: {
    'pages/index/index': { style: { navigationStyle: 'custom', navigationBarTitleText: '' } },
    'pages/education/work': { style: { navigationStyle: 'custom', navigationBarTitleText: '' } },
    'pages/education/learn': { style: { navigationStyle: 'custom', navigationBarTitleText: '' } },
    'pagesMember/education/detail': {
      style: { navigationStyle: 'custom', navigationBarTitleText: '' },
    },
    'pagesMember/education/study': {
      style: { navigationStyle: 'custom', navigationBarTitleText: '' },
    },
    'pages/my/my': { style: { navigationStyle: 'custom', navigationBarTitleText: '' } },
    'pagesMember/password/password': {
      style: { navigationStyle: 'custom', navigationBarTitleText: '' },
    },
    'pagesMember/message/index': {
      style: { navigationStyle: 'custom', navigationBarTitleText: '' },
    },
    'pagesMember/message/detail': {
      style: { navigationStyle: 'custom', navigationBarTitleText: '' },
    },
  },
  views: {
    HOME: 'pages/index/index',
    APP_REPORT: 'pages/education/work',
    APP_ANALYTIC: 'pages/education/learn',
    EDU_DETAIL: 'pagesMember/education/detail',
    EDU_STUDY: 'pagesMember/education/study',
    PROFILE_HOME: 'pages/my/my',
    PASSWORD: 'pagesMember/password/password',
    MESSAGE_INBOX: 'pagesMember/message/index',
    MESSAGE_DETAIL: 'pagesMember/message/detail',
  },
  messages: LOCALE_MESSAGES,
})
