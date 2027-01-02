/** 微信使用原生单选框，去掉底座个人信息页只适用于 H5 自定义元素的选择器。 */
module.exports = () => ({
  postcssPlugin: 'weapp-profile',
  /** 保留同组中微信能识别的选择器，避免 WXSS 解析裸子伪类失败。 */
  Rule(rule) {
    if (!rule.selector.includes('.profile-radio')) return
    const selectors = rule.selectors.filter((selector) => !/\btaro-(label|radio)-core\b/.test(selector))
    if (!selectors.length) rule.remove()
    else if (selectors.length !== rule.selectors.length) rule.selectors = selectors
  },
})
