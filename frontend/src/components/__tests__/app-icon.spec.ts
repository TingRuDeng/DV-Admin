import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import { PhMagnifyingGlass, PhQuestion } from "@phosphor-icons/vue";
import AppIcon from "@/components/AppIcon/index.vue";
import { resolveAppIcon } from "@/components/AppIcon/icon-map";

describe("AppIcon", () => {
  it("resolves known names and falls back for unknown names", () => {
    expect(resolveAppIcon("search")).toBe(PhMagnifyingGlass);
    expect(resolveAppIcon("unknown")).toBe(PhQuestion);
  });

  it("forwards size and weight to Phosphor and keeps decorative icons hidden", () => {
    const wrapper = mount(AppIcon, {
      props: { name: "search", weight: "duotone" },
    });

    expect(wrapper.attributes("aria-hidden")).toBe("true");
    expect(wrapper.find("svg").exists()).toBe(true);
    const phosphorIcon = wrapper.findComponent(PhMagnifyingGlass);
    expect(phosphorIcon.props("size")).toBe(18);
    expect(phosphorIcon.props("weight")).toBe("duotone");
  });

  it("uses regular weight by default", () => {
    const wrapper = mount(AppIcon, { props: { name: "search" } });
    const phosphorIcon = wrapper.findComponent(PhMagnifyingGlass);

    expect(phosphorIcon.props("weight")).toBe("regular");
  });
});
