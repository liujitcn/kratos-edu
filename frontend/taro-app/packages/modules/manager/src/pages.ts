import type { KratosTaroPageConfig } from '@liujitcn/kratos-taro-app-core'

/** manager 页面编译配置。 */
export const managerPages: Record<string, KratosTaroPageConfig> = {
  'pages/index/index': { style: { navigationStyle: 'custom', navigationBarTitleText: '' } },
  'pages/education/work': { style: { navigationStyle: 'custom', navigationBarTitleText: '' } },
  'pages/education/learn': { style: { navigationStyle: 'custom', navigationBarTitleText: '' } },
  'pagesMember/education/detail': { style: { navigationStyle: 'custom', navigationBarTitleText: '' } },
  'pagesMember/education/study': { style: { navigationStyle: 'custom', navigationBarTitleText: '' } },
  'pages/my/my': { style: { navigationStyle: 'custom', navigationBarTitleText: '' } },
  'pagesMember/message/index': { style: { navigationStyle: 'custom', navigationBarTitleText: '' } },
  'pagesMember/message/detail': { style: { navigationStyle: 'custom', navigationBarTitleText: '' } },
}
