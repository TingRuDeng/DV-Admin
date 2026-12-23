import { readFileSync } from "node:fs";
import { resolve } from "node:path";

import { describe, expect, it } from "vitest";

const NOTIFICATION_SOURCE = readFileSync(
  resolve(process.cwd(), "src/components/Notification/index.vue"),
  "utf8"
);

describe("Notification 订阅消息类型治理", () => {
  it("订阅消息不能回退到显式 any", () => {
    expect(NOTIFICATION_SOURCE).not.toMatch(/message:\s*any/);
  });

  it("通知组件不得依赖 STOMP，必须使用 SSE 组合式函数并显式处理发布与撤回", () => {
    expect(NOTIFICATION_SOURCE).not.toContain("@stomp/stompjs");
    expect(NOTIFICATION_SOURCE).not.toContain("useStomp");
    expect(NOTIFICATION_SOURCE).toContain("useNoticeStream");
    expect(NOTIFICATION_SOURCE).toContain("handleNoticePublished");
    expect(NOTIFICATION_SOURCE).toContain("handleNoticeRevoked");
    expect(NOTIFICATION_SOURCE).toContain("NoticeStreamPublishedPayload");
    expect(NOTIFICATION_SOURCE).toContain("NoticeStreamRevokedPayload");
  });

  it("通知流组合式函数必须在解析边界校验事件载荷", () => {
    const streamSource = readFileSync(
      resolve(process.cwd(), "src/composables/notice/useNoticeStream.ts"),
      "utf8"
    );
    expect(streamSource).not.toMatch(/:\s*any\b/);
    expect(streamSource).toContain("parsePublishedPayload");
    expect(streamSource).toContain("parseRevokedPayload");
    expect(streamSource).toContain("parseStreamClosedReason");
  });
});
