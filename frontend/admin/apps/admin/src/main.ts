import { bootstrapAdminApp, registerLocaleChangeHandler, setAdminDocumentTitle } from "@liujitcn/kratos-admin-core";
import { useUserStore } from "@liujitcn/kratos-admin-core/stores/runtime";
import adminModules from "./modules";

const globalState = JSON.parse(window.localStorage.getItem("admin-global") ?? "null") as {
  primary?: string;
  isDark?: boolean;
} | null;
if (globalState) {
  const dot = document.querySelectorAll<HTMLElement>(".dot i");
  const html = document.querySelector("html");
  if (globalState.primary) dot.forEach(item => (item.style.background = globalState.primary ?? ""));
  if (globalState.isDark && html) html.style.background = "#141414";
}

// 仅替换教师登录后的默认落点，保留消息深链和手动访问系统仪表盘的入口。
void bootstrapAdminApp({ modules: adminModules }).then(app => {
  const router = app.config.globalProperties.$router;
  // 底座刷新动态路由后，当前路由的 meta 仍是切换前的副本。
  registerLocaleChangeHandler(() => {
    const route = router.currentRoute.value;
    const { title, titleKey } = router.resolve(route.fullPath).meta;
    if (!titleKey && typeof title === "string") setAdminDocumentTitle(title);
  });
  router.beforeResolve((to, from) => {
    if (from.name !== "Login" || to.fullPath !== "/dashboard") return;
    if (useUserStore().userInfo.role_code === "teacher" && router.hasRoute("ReportDesk")) {
      return { name: "ReportDesk", replace: true };
    }
  });
});
