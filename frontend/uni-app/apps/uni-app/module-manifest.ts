import { coreModule } from '@liujitcn/kratos-uni-app-core/module'
import { systemModule } from '@liujitcn/kratos-uni-app-system/module'
import localModule0 from '@manager/uni-app-module'

// 日文个人中心使用本端译名，弹窗取消按钮遵循平台的四个全角字符限制。
const japanese = localModule0.messages?.['ja-JP']
const messages = {
  ...coreModule.messages,
  'ja-JP': {
    ...coreModule.messages['ja-JP'],
    'core.navigation.my': japanese?.['module.edu.me'] ?? coreModule.messages['ja-JP']['core.navigation.my'],
    'common.action.cancel': japanese?.['module.edu.cancel'] ?? coreModule.messages['ja-JP']['common.action.cancel'],
  },
}

/** 宿主唯一模块清单，顺序决定静态视图覆盖优先级。 */
export const moduleManifest = [{ ...coreModule, messages }, systemModule, localModule0]
