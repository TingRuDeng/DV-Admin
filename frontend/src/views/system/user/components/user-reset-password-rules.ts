import type { FormItemRule, FormRules } from "element-plus";
import type { PasswordPolicy } from "@/api/information-api";
import { passwordLengthError } from "@/utils/password-policy";

/**
 * 生成重置密码表单规则。长度策略在打开弹窗后异步加载，因此通过 getter 读取最新值。
 */
export function createUserResetPasswordRules(
  getPolicy: () => PasswordPolicy | null,
  getNewPassword: () => string
): FormRules {
  const validateNewPassword: FormItemRule["validator"] = (_rule, value, callback) => {
    if (!value) {
      callback(new Error("请输入新密码"));
      return;
    }

    const error = passwordLengthError(String(value), getPolicy());
    if (error) {
      callback(new Error(error));
      return;
    }
    callback();
  };

  const validateConfirmPassword: FormItemRule["validator"] = (_rule, value, callback) => {
    if (!value) {
      callback(new Error("请再次输入新密码"));
      return;
    }
    if (value !== getNewPassword()) {
      callback(new Error("两次输入的密码不一致"));
      return;
    }
    callback();
  };

  return {
    newPassword: [
      { required: true, message: "请输入新密码", trigger: "blur" },
      { validator: validateNewPassword, trigger: "blur" },
    ],
    confirmPassword: [
      { required: true, message: "请再次输入新密码", trigger: "blur" },
      { validator: validateConfirmPassword, trigger: "blur" },
    ],
  };
}
