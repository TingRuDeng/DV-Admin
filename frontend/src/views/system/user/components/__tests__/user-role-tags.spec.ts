import { mount } from "@vue/test-utils";
import ElementPlus, { ElTooltip } from "element-plus";
import { describe, expect, it } from "vitest";
import UserRoleTags from "../UserRoleTags.vue";

function mountRoleTags(value?: string) {
  return mount(UserRoleTags, {
    props: { value },
    global: {
      plugins: [ElementPlus],
    },
  });
}

describe("用户角色紧凑标签", () => {
  it("空值与空白角色显示破折号", () => {
    for (const value of [undefined, "", " , , "]) {
      const wrapper = mountRoleTags(value);
      expect(wrapper.text()).toBe("—");
      expect(wrapper.findAll(".el-tag")).toHaveLength(0);
      wrapper.unmount();
    }
  });

  it("单角色与双角色单行显示紧凑标签且不出现折叠", () => {
    const one = mountRoleTags("管理员");
    expect(one.findAll(".el-tag").map((tag) => tag.text())).toEqual(["管理员"]);
    expect(one.findComponent(ElTooltip).exists()).toBe(false);
    one.unmount();

    const two = mountRoleTags("管理员, 运营");
    expect(two.findAll(".el-tag").map((tag) => tag.text())).toEqual(["管理员", "运营"]);
    expect(two.findComponent(ElTooltip).exists()).toBe(false);
    two.unmount();
  });

  it("超过两个角色显示前两个和加N，并在悬浮提示展示完整名单", () => {
    const wrapper = mountRoleTags(" 管理员 , 运营 ,访客, 审计 ");

    expect(wrapper.findAll(".el-tag").map((tag) => tag.text())).toEqual(["管理员", "运营", "+2"]);
    expect(wrapper.findComponent(ElTooltip).props("content")).toBe("管理员、运营、访客、审计");
    expect(wrapper.find(".ff-user-role-tags__more").text()).toBe("+2");
    wrapper.unmount();
  });
});
