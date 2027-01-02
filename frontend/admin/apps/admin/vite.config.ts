import { defineAdminViteConfig } from "@liujitcn/kratos-admin-core/vite.config";
import { defineConfig } from "vite";
import { adminModuleOptimizeDependencies, adminModulePackages } from "./src/module-manifest";

const adminConfig = defineAdminViteConfig({
  modulePackages: adminModulePackages,
  optimizeDependencies: adminModuleOptimizeDependencies,
  outputDirectory: "../../../../backend/web/admin"
});

// 底座 0.1.50 的铃铛和收件箱共用教育动作映射和通知译文。
export default defineConfig(env => {
  const config = adminConfig(env);
  config.plugins = [
    ...(config.plugins ?? []),
    {
      name: "manager-education-notifications",
      enforce: "pre",
      /** 只为铃铛与收件箱接入教育消息展示适配，保留底座消息管理的原始内容。 */
      transform(code, id) {
        if (
          id.endsWith("/kratos-admin-system/dist/package/src/components/notification/Notification.vue") ||
          id.endsWith("/kratos-admin-system/dist/package/src/views/message/inbox/index.vue")
        ) {
          return code.replace("@liujitcn/kratos-admin-system/api/base/v1/notification", "@manager/admin-module/api/base/v1/notification");
        }
        if (!id.endsWith("/kratos-admin-system/dist/package/src/utils/notification-action.ts")) return;
        const signature = /export function resolveNotificationAction\([^)]*\)[^{]*\{/;
        if (!signature.test(code)) this.error("请核对管理端底座的消息动作映射");
        return (
          'import { resolveEducationNotification } from "@manager/admin-module/api/manager/notification";\n' +
          code.replace(signature, '$&\n  if (actionTarget === "EDU_DETAIL") return resolveEducationNotification(actionParams);')
        );
      }
    }
  ];
  return config;
});
