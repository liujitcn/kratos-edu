import { coreModule } from '@liujitcn/kratos-taro-app-core'
import { systemModule } from '@liujitcn/kratos-taro-app-system'
import { managerModule as localModule0 } from '@manager/taro-app-module'

/** 宿主唯一模块清单，顺序决定静态视图覆盖优先级。 */
export const moduleManifest = [coreModule, systemModule, localModule0]

const messages = {
  ...coreModule.messages,
  'ja-JP': {
    ...coreModule.messages['ja-JP'],
    // 平台弹窗按钮最多显示四个全角字符。
    'common.action.cancel': localModule0.messages['ja-JP']['module.edu.cancel'],
    'core.navigation.my': localModule0.messages['ja-JP']['module.edu.me'],
  },
}

/** 构建器只读取静态清单，运行时为个人中心和标签栏复用教育模块的日文译名。 */
export const runtimeModules = moduleManifest.map((item) =>
  item === coreModule ? { ...coreModule, messages } : item,
)
