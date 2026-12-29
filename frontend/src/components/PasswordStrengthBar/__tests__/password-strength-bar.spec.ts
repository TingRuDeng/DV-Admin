import { mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import PasswordStrengthBar from "../index.vue";

function render(password: string, minLength?: number) {
  return mount(PasswordStrengthBar, {
    props: minLength === undefined ? { password } : { password, minLength },
  });
}

beforeEach(() => {
  vi.stubGlobal("useI18n", () => ({
    t: (key: string, params?: Record<string, unknown>) =>
      params?.count === undefined ? key : `${key}:${params.count}`,
  }));
});

afterEach(() => vi.unstubAllGlobals());

describe("PasswordStrengthBar", () => {
  it("caps passwords shorter than the default minimum length at fair", () => {
    const wrapper = render("ValidPass1!x"); // 12 位，低于默认 15 位

    expect(wrapper.find(".password-strength__label").text()).toBe("passwordStrength.fair");
    expect(wrapper.find(".password-strength__fill--fair").exists()).toBe(true);
    expect(wrapper.find(".password-strength__fill").attributes("style")).toContain("width: 50%");
    expect(wrapper.find(".password-strength__hint").text()).toBe(
      "passwordStrength.minLengthHint:3"
    );
    expect(wrapper.find(".password-strength").attributes("aria-label")).toContain(
      "passwordStrength.minLengthHint:3"
    );
  });

  it("reaches strong once the password meets the minimum length", () => {
    const wrapper = render("ValidPassword123!"); // 16 位且含数字、大写、特殊字符

    expect(wrapper.find(".password-strength__label").text()).toBe("passwordStrength.strong");
    expect(wrapper.find(".password-strength__fill--strong").exists()).toBe(true);
    expect(wrapper.find(".password-strength__hint").exists()).toBe(false);
  });

  it("honours a custom minimum length from backend policy", () => {
    const wrapper = render("ValidPassword123!", 20);

    expect(wrapper.find(".password-strength__label").text()).toBe("passwordStrength.fair");
    expect(wrapper.find(".password-strength__hint").text()).toBe(
      "passwordStrength.minLengthHint:3"
    );
  });
});
