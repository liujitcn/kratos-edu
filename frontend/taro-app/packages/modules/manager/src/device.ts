import Taro from '@tarojs/taro'
import qrCode from 'qrcode-generator'
import {
  getLocaleRequestHeaders,
  installAppNavigation,
  navigateAppView,
  resolveStaticView,
  setAppMenuBadge,
  t,
  useAppNavigation,
  useSettingStore,
  useUserStore,
} from '@liujitcn/kratos-taro-app-core'
import {
  getRequestAccessToken,
  sourceClient,
  requestBaseURL,
} from '@liujitcn/kratos-taro-app-core/utils/http'
import { pauseNotificationPolling } from '@liujitcn/kratos-taro-app-system'
import { menus, printSheet, scanCamera, type Device } from './views/parent'
import { api } from './api'

/** 隔离端侧能力，所有教育请求均通过当前宿主鉴权。 */
export function createDevice(): Device {
  const alert = (title: string) => {
    void Taro.showToast({ title, icon: 'none' })
  }
  const reset = (key: string) => {
    const route = resolveStaticView(key)
    if (route) void Taro.reLaunch({ url: '/' + route })
  }
  return {
    api,
    t,
    alert,
    reset,
    canAsk: () =>
      useSettingStore.getState().aiEnabled === true &&
      !!resolveStaticView('AI') &&
      useAppNavigation.getState().menus.some((menu) => menu.viewKey === 'AI'),
    authenticated: () => useUserStore.getState().isAuthenticated(),
    prompt: async (content) =>
      (
        await Taro.showModal({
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
        .map(([name, value]) => encodeURIComponent(name) + '=' + encodeURIComponent(value))
        .join('&')
      if (route) void Taro.navigateTo({ url: '/' + route + '?' + query })
    },
    menus: (linked, restricted) => {
      // 教育页按当前孩子或任教学科对账，避免全账号摘要覆盖范围内的未读数。
      pauseNotificationPolling()
      const current = useAppNavigation.getState().menus
      installAppNavigation(menus(current, linked, restricted, t))
    },
    lock: () => {
      void useUserStore
        .getState()
        .clearUserData()
        .finally(() => reset('LOGIN'))
    },
    badge: (count) => setAppMenuBadge('MESSAGE_INBOX', count),
    choose: async (count) => {
      const result = await Taro.chooseImage({
        count,
        sourceType: ['album', 'camera'],
        sizeType: ['compressed'],
      })
      return Array.isArray(result.tempFilePaths) ? result.tempFilePaths : [result.tempFilePaths]
    },
    upload: async (filePath, fileType) => {
      const token = await getRequestAccessToken()
      const result = await Taro.uploadFile({
        url: requestBaseURL + '/v1/base/file/multi',
        name: 'file',
        filePath,
        formData: { fileType, accessMode: '2' },
        header: {
          ...getLocaleRequestHeaders(),
          'source-client': sourceClient,
          Authorization: token,
        },
      })
      if (result.statusCode !== 200) throw new Error(t('core.file.upload_failed'))
      const file = JSON.parse(result.data).files?.[0]
      if (!file?.url) throw new Error(t('core.file.upload_failed'))
      return file.url
    },
    preview: (urls, index) => {
      void Taro.previewImage({ urls, current: urls[index] })
    },
    scan: async () => {
      if (process.env.TARO_ENV === 'h5')
        return scanCamera(t('common.action.cancel'), t('module.edu.noCamera'))

      const result = await Taro.scanCode({
        onlyFromCamera: true,
        scanType: ['qrCode'],
      })
      return result.result
    },
    qr: (token) => {
      const code = qrCode(0, 'M')
      code.addData(token)
      code.make()
      return code.createDataURL(6, 24)
    },
    print: (text) => {
      if (typeof window !== 'undefined' && printSheet(text)) return
      void Taro.setClipboardData({
        data: text,
        success: () => alert(t('module.edu.copied')),
      })
    },
  }
}
