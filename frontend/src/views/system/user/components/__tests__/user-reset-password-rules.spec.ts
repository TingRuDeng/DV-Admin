import { describe, expect, it } from "vitest";
import { createUserResetPasswordRules } from "../user-reset-password-rules";

const policy = { minLength: 15, maxLength: 128 };

type Validator = (rule: unknown, value: unknown, callback: (error?: Error) => void) => void;

function runValidator(validator: Validator | undefined, value: string) {
  return new Promise<Error | undefined>((resolve) => {
    validator?.({}, value, (error) => resolve(error));
  });
}

function readValidator(rule: unknown): Validator | undefined {
  return typeof rule === "object" && rule !== null && "validator" in rule
    ? (rule.validator as Validator)
    : undefined;
}

function secondRule(rule: unknown): unknown {
  if (!rule) return undefined;
  const list = Array.isArray(rule) ? rule : [rule];
  return list[1];
}

describe("user reset password rules", () => {
  it("rejects passwords outside the server policy", async () => {
    const rules = createUserResetPasswordRules(
      () => policy,
      () => "ValidPassword123!"
    );
    const newPasswordRule = secondRule(rules.newPassword);
    const validator = readValidator(newPasswordRule);

    const tooShort = await runValidator(validator, "short");
    expect(tooShort?.message).toContain("15-128");

    const valid = await runValidator(validator, "ValidPassword123!");
    expect(valid).toBeUndefined();
  });

  it("rejects mismatched confirmation and accepts an exact match", async () => {
    const rules = createUserResetPasswordRules(
      () => policy,
      () => "ValidPassword123!"
    );
    const confirmRule = secondRule(rules.confirmPassword);
    const validator = readValidator(confirmRule);

    const mismatch = await runValidator(validator, "AnotherPassword123!");
    expect(mismatch?.message).toBe("两次输入的密码不一致");

    const match = await runValidator(validator, "ValidPassword123!");
    expect(match).toBeUndefined();
  });

  it("reports missing policy instead of silently accepting the password", async () => {
    const rules = createUserResetPasswordRules(
      () => null,
      () => "ValidPassword123!"
    );
    const newPasswordRule = secondRule(rules.newPassword);
    const validator = readValidator(newPasswordRule);

    const error = await runValidator(validator, "ValidPassword123!");
    expect(error?.message).toBe("密码规则尚未加载，请重试");
  });
});
