import { describe, expect, it } from "vitest";
import { mount } from "@vue/test-utils";
import { defineComponent } from "vue";
import NoticeStatusTag from "../NoticeStatusTag.vue";
import NoticeOptionTag from "../NoticeOptionTag.vue";

const ElTagStub = defineComponent({
  props: {
    type: { type: String, default: undefined },
    effect: { type: String, default: undefined },
    size: { type: String, default: undefined },
  },
  template: "<span class='el-tag-stub'><slot /></span>",
});

function mountStatus(kind: "target" | "publish", value: number) {
  return mount(NoticeStatusTag, {
    props: { kind, value },
    global: { stubs: { "el-tag": ElTagStub } },
  });
}

function mountOption(kind: "type" | "level", value: string | number) {
  return mount(NoticeOptionTag, {
    props: { kind, value },
    global: { stubs: { "el-tag": ElTagStub } },
  });
}

describe("notice tag semantics", () => {
  it("renders target type as a type tag, with primary only for all-users", () => {
    const all = mountStatus("target", 1);
    expect(all.find(".el-tag-stub").classes()).toContain("ff-type-tag");
    expect(all.find(".el-tag-stub").classes()).toContain("ff-type-tag--primary");
    expect(all.find(".el-tag-stub").classes()).not.toContain("ff-status-tag");

    const specified = mountStatus("target", 2);
    expect(specified.find(".el-tag-stub").classes()).toContain("ff-type-tag");
    expect(specified.find(".el-tag-stub").classes()).not.toContain("ff-type-tag--primary");
  });

  it("keeps publish status on the status-tag contract", () => {
    const published = mountStatus("publish", 1);
    expect(published.find(".el-tag-stub").classes()).toContain("ff-status-tag");
    expect(published.find(".el-tag-stub").classes()).toContain("ff-management-status");
    expect(published.find(".el-tag-stub").classes()).toContain("success");

    const revoked = mountStatus("publish", -1);
    expect(revoked.find(".el-tag-stub").classes()).toContain("warning");
    expect(revoked.find(".el-tag-stub").classes()).toContain("ff-management-status");
  });

  it("uses neutral type tags and primary for important notice types", () => {
    const upgrade = mountOption("type", 1);
    expect(upgrade.find(".el-tag-stub").classes()).toContain("ff-type-tag");
    expect(upgrade.find(".el-tag-stub").classes()).not.toContain("ff-type-tag--primary");

    const security = mountOption("type", 3);
    expect(security.find(".el-tag-stub").classes()).toContain("ff-type-tag--primary");

    const news = mountOption("type", 5);
    expect(news.find(".el-tag-stub").classes()).toContain("ff-type-tag--primary");
  });

  it("maps notice levels to status-tag semantic classes", () => {
    expect(mountOption("level", "L").find(".el-tag-stub").classes()).toContain("info");
    expect(mountOption("level", "M").find(".el-tag-stub").classes()).toContain("warning");
    expect(mountOption("level", "H").find(".el-tag-stub").classes()).toContain("danger");

    const high = mountOption("level", "H");
    expect(high.find(".el-tag-stub").classes()).toContain("ff-status-tag");
    expect(high.find(".el-tag-stub").classes()).not.toContain("ff-type-tag");
  });
});
