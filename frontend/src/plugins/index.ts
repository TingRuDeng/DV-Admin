import type { App } from "vue";

import { setupDirective } from "@/directives";
import { setupI18n } from "@/lang";
import router, { setupRouter } from "@/router";
import { setupStore } from "@/store";
import { setupClientDiagnostics } from "@/utils/client-diagnostics";
import { setupPermission } from "./permission";
import { setupWebSocket } from "./websocket";

export default {
  install(app: App<Element>) {
    // 自定义指令(directive)
    setupDirective(app);
    // 路由(router)
    setupRouter(app);
    // 前端诊断留痕与受控异常上报
    setupClientDiagnostics(app, router);
    // 状态管理(store)
    setupStore(app);
    // 国际化
    setupI18n(app);
    // 路由守卫
    setupPermission();
    // WebSocket服务
    setupWebSocket();
  },
};
