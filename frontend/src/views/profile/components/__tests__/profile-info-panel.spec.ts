import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import ProfileInfoPanel from "../ProfileInfoPanel.vue";
import type { UserProfile } from "@/api/information-api";

const AppIconStub = {
  props: ["name"],
  template: `<i class="app-icon-stub" :data-name="name" />`,
};

const DataPanelStub = {
  template: "<section><slot /></section>",
};

function render(gender: number | undefined) {
  const profile = {
    username: "admin",
    gender,
    mobile: "",
    email: "",
    deptName: "研发部",
  } as unknown as UserProfile;

  return mount(ProfileInfoPanel, {
    props: { profile },
    global: {
      stubs: {
        DataPanel: DataPanelStub,
        AppIcon: AppIconStub,
        "el-descriptions": { template: "<div><slot /></div>" },
        "el-descriptions-item": { template: "<div><slot /></div>" },
      },
    },
  });
}

describe("ProfileInfoPanel", () => {
  it("shows the matching gender icon and hides it for unspecified gender", () => {
    expect(render(1).find(".app-icon-stub").attributes("data-name")).toBe("mars");
    expect(render(2).find(".app-icon-stub").attributes("data-name")).toBe("venus");
    expect(render(0).find(".app-icon-stub").exists()).toBe(false);
    expect(render(undefined).find(".app-icon-stub").exists()).toBe(false);
  });
});
