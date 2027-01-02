import {
  bootstrapKratosApp,
  coreModule,
  getCurrentLocale,
  initializeAppNavigation,
  pinia,
  registerKratosAppModules,
  registerUserStoreExtension,
  setAppNavigationAdapter,
  t,
} from '@liujitcn/kratos-uni-app-core'
// #ifdef H5
import { useI18n as useUniI18n } from '@dcloudio/uni-h5'
// #endif
import { defBaseMenuService } from '@liujitcn/kratos-uni-app-core/api/system/app/v1/base_menu'
import { createSSRApp } from 'vue'
import App from './App.uvue'
import { moduleManifest } from './module-manifest'
import '@liujitcn/kratos-uni-app-system'
import '@liujitcn/kratos-uni-app-core/styles/base.scss'
import '@manager/uni-app-module/styles.scss'

registerKratosAppModules(moduleManifest)
setAppNavigationAdapter({
  /** 登录和设置页也使用教师端的班级、学情标签，保留服务端菜单和访问范围。 */
  async list() {
    const response = await defBaseMenuService.ListBaseMenu()
    // 受限设备返回空菜单，Proto JSON 会省略空数组。
    response.items ??= []
    for (const { meta } of response.items) {
      if (meta?.app?.view_key === 'APP_REPORT') meta.title = t('module.edu.classTab')
      if (meta?.app?.view_key === 'APP_ANALYTIC') meta.title = t('module.edu.analysisTab')
    }
    return response
  },
})
registerUserStoreExtension({
  onLogin: initializeAppNavigation,
  onLogout: initializeAppNavigation,
  onSilentLogout: initializeAppNavigation,
})

/** 创建 uni-app x 宿主实例。 */
export function createApp() {
  const app = bootstrapKratosApp({
    app: App,
    createSSRApp,
    pinia,
    modules: moduleManifest,
  })
  // #ifdef H5
  // uni-h5 内置的选择器缺少日语，冷启动时也需要应用已保存的语言。
  const picker = useUniI18n()
  picker.add('ja-JP', {
    'uni.picker.cancel': coreModule.messages['ja-JP']['common.action.cancel'],
    'uni.picker.done': coreModule.messages['ja-JP']['common.action.confirm'],
  })
  picker.setLocale(getCurrentLocale())
  // #endif
  return app
}
