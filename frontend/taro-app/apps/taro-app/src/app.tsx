import type { PropsWithChildren } from 'react'
import { useDidHide, useDidShow, useLaunch } from '@tarojs/taro'
import { bootstrapKratosTaroApp, setAppNavigationAdapter, t } from '@liujitcn/kratos-taro-app-core'
import { defBaseMenuService } from '@liujitcn/kratos-taro-app-core/api/system/app/v1/base_menu'
import {
  pauseNotificationPolling,
  resumeNotificationPolling,
} from '@liujitcn/kratos-taro-app-system'
import { runtimeModules } from './module-manifest'
import './app.scss'

if (process.env.TARO_ENV === 'h5') {
  // Taro H5 的选择器默认使用中文。打开前设置公开的 textProps，兼顾底座和业务页。
  document.addEventListener('click', (event) => {
    if (!(event.target instanceof Element)) return
    const picker = event.target.closest<HTMLElement & { textProps: Record<string, string> }>('taro-picker-core')
    if (picker) {
      picker.textProps = { cancelText: t('common.action.cancel'), okText: t('common.action.confirm') }
    }
  }, true)
}

setAppNavigationAdapter({
  /** 登录和设置页也使用家长端的标签，保留服务端菜单和访问范围。 */
  async list() {
    const response = await defBaseMenuService.ListBaseMenu()
    // 受限设备返回空菜单，Proto JSON 会省略空数组。
    response.items ??= []
    for (const { meta } of response.items) {
      if (meta?.app?.view_key === 'APP_REPORT') meta.title = t('module.edu.workTab')
      if (meta?.app?.view_key === 'APP_ANALYTIC') meta.title = t('module.edu.practiceTab')
      if (meta?.app?.view_key === 'PROFILE_HOME') meta.title = t('core.navigation.my')
    }
    return response
  },
})

/** Taro 宿主根组件。 */
export default function App({ children }: PropsWithChildren) {
  useLaunch(() => {
    bootstrapKratosTaroApp({ modules: runtimeModules })
  })
  useDidShow(() => resumeNotificationPolling())
  useDidHide(() => pauseNotificationPolling())
  return children
}
