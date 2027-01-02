/** 底座 0.1.50 的退出登录和密码设置弹窗缺少按钮译文，编译时复用页面已有的 t。 */
module.exports = function localizeAccountModal(source) {
  const call = 'Taro.showModal({'
  if (!source.includes(call)) throw new Error('请核对底座账号页面的弹窗实现')
  return source.replace(call, `${call}
    cancelText: t('common.action.cancel'),
    confirmText: t('common.action.confirm'),`)
}
