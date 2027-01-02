import qrcode from 'qrcode-generator'
import {
  installAppNavigation,
  navigateAppView,
  resolveStaticView,
  setAppMenuBadge,
  t,
  useAppNavigation,
  useSettingStore,
  useUserStore,
} from '@liujitcn/kratos-uni-app-core'
import { pauseNotificationPolling } from '@liujitcn/kratos-uni-app-system'
import { menus, scanCamera, type Device } from './views/teacher'
import { api } from './api'

/** 隔离端侧能力，所有教育请求均通过当前宿主鉴权。 */
export function createDevice(): Device {
  const user = useUserStore()
  const navigation = useAppNavigation()
  const alert = (title: string) => {
    void uni.showToast({ title, icon: 'none' })
  }
  const reset = (key: string) => {
    const route = resolveStaticView(key)
    if (route) void uni.reLaunch({ url: '/' + route })
  }
  return {
    api,
    t,
    alert,
    reset,
    canAsk: () =>
      useSettingStore().aiEnabled &&
      !!resolveStaticView('AI') &&
      navigation.menus.value.some((menu) => menu.viewKey === 'AI'),
    authenticated: () => user.isAuthenticated(),
    prompt: async (content) =>
      (
        await uni.showModal({
          title: t('module.edu.confirm'),
          content,
          cancelText: t('common.action.cancel'),
          confirmText: t('common.action.confirm'),
          confirmColor: '#039e8c',
        })
      ).confirm,
    view: (key, params = {}) => {
      if (key !== 'EDU_DETAIL') return navigateAppView(key, params)
      const route = resolveStaticView(key)
      const query = Object.entries(params)
        .map(([key, value]) => encodeURIComponent(key) + '=' + encodeURIComponent(value))
        .join('&')
      if (route) void uni.navigateTo({ url: '/' + route + '?' + query })
    },
    menus: (linked, restricted, canTeach) => {
      // 教育页按当前孩子或任教学科对账，避免全账号摘要覆盖范围内的未读数。
      pauseNotificationPolling()
      const current = navigation.menus.value
      installAppNavigation(menus(current, linked, restricted, t, canTeach))
    },
    lock: () => {
      void user.clearUserData().finally(() => reset('LOGIN'))
    },
    badge: (count) => setAppMenuBadge('MESSAGE_INBOX', count),
    preview: (urls, index) => {
      void uni.previewImage({ urls, current: urls[index] })
    },
    scan: async () => {
      // #ifdef H5
      if (typeof window !== 'undefined')
        return scanCamera(t('common.action.cancel'), t('module.edu.noCamera'))
      // #endif
      const result = await uni.scanCode({
        onlyFromCamera: true,
        scanType: ['qrCode'],
      })
      return result.result
    },
    qr: (token) => {
      const code = qrcode(0, 'M')
      code.addData(token)
      code.make()
      return code.createDataURL(6, 24)
    },
    print: (text) => {
      if (typeof window !== 'undefined' && printSheet(text)) return
      void uni.setClipboardData({
        data: text,
        success: () => alert(t('module.edu.copied')),
      })
    },
  }
}
