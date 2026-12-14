import request from "@/utils/request";
const AUTH_BASE_URL = "/api/oauth";

const AuthAPI = {
  /** 登录接口*/
  login(data: LoginFormData) {
    return request<unknown, LoginResult>({
      url: `${AUTH_BASE_URL}/login/`,
      method: "post",
      data,
    });
  },

  /** 发起单点登录：后端生成 state、nonce 和 PKCE，返回身份提供方授权地址 */
  oidcAuthorize() {
    return request<unknown, OidcAuthorization>({
      url: `${AUTH_BASE_URL}/oidc/authorize/`,
      method: "post",
      headers: {
        Authorization: "no-auth",
      },
    });
  },

  /** 用授权码完成单点登录，返回与密码登录相同的本地令牌 */
  oidcLogin(data: OidcLoginData) {
    return request<unknown, LoginResult>({
      url: `${AUTH_BASE_URL}/oidc/login/`,
      method: "post",
      data,
      headers: {
        Authorization: "no-auth",
      },
    });
  },

  /** 获取身份提供方的退出地址（RP-initiated logout）；IdP 不支持时 endSessionUrl 为 null */
  oidcEndSession() {
    return request<unknown, { endSessionUrl: string | null }>({
      url: `${AUTH_BASE_URL}/oidc/end-session/`,
      method: "get",
    });
  },

  /** 刷新 token 接口*/
  refreshToken(refreshToken: string) {
    return request<unknown, LoginResult>({
      url: `${AUTH_BASE_URL}/refresh-token/`,
      method: "post",
      data: { refreshToken },
      headers: {
        Authorization: "no-auth",
      },
    });
  },

  /** 退出登录接口：带上当前会话的刷新令牌，退出后服务端不再用它签发新令牌 */
  logout(refreshToken?: string) {
    return request({
      url: `${AUTH_BASE_URL}/logout/`,
      method: "post",
      data: refreshToken ? { refreshToken } : undefined,
    });
  },

  /**
   * 获取当前登录用户信息
   *
   * @returns 登录用户昵称、头像信息，包括角色和权限
   */
  getInfo() {
    return request<unknown, UserInfo>({
      url: `${AUTH_BASE_URL}/info/`,
      method: "get",
    });
  },

  /** 获取当前用户的路由列表 */
  getRoutes() {
    return request<unknown, RouteVO[]>({ url: `${AUTH_BASE_URL}/menus/routes/`, method: "get" });
  },

  /** 获取验证码接口*/
  getCaptcha() {
    return request<unknown, CaptchaInfo>({
      url: `${AUTH_BASE_URL}/captcha/`,
      method: "get",
    });
  },
};

export default AuthAPI;

/** 登录表单数据 */
export interface LoginFormData {
  /** 用户名 */
  username: string;
  /** 密码 */
  password: string;
  /** 验证码缓存key */
  captchaKey: string;
  /** 验证码 */
  captchaCode: string;
  /** 记住我 */
  rememberMe: boolean;
}

/** 登录用户信息 */
export interface UserInfo {
  /** 用户ID */
  id?: string;

  /** 用户名 */
  username?: string;

  /** 昵称 */
  name?: string;

  /** 头像URL */
  avatar?: string;

  /** 部门名称 */
  deptName?: string;

  /** 邮箱 */
  email?: string;

  /** 性别 */
  gender?: number;

  /** 手机号 */
  mobile?: string;

  /** 角色名称 */
  roleNames?: string;

  /** 角色 */
  roles: string[];

  /** 权限 */
  perms: string[];
}

/** 登录响应 */
export interface LoginResult {
  /** 访问令牌 */
  accessToken: string;
  /** 刷新令牌 */
  refreshToken: string;
  /** 令牌类型 */
  tokenType: string;
  /** 过期时间(秒) */
  expiresIn: number;
  /** 刷新令牌过期时间(秒)，双后端 5 字段响应提供 */
  refreshExpiresIn?: number;
}

/** 单点登录发起结果 */
export interface OidcAuthorization {
  /** 身份提供方授权地址 */
  authorizationUrl: string;
  /** 回调时用于校验的 state */
  state: string;
  /** 只下发给发起方的流程密钥，兑换授权码时必须回传 */
  flowSecret: string;
}

/** 单点登录兑换参数 */
export interface OidcLoginData {
  /** 身份提供方回调的授权码 */
  authorizationCode: string;
  state: string;
  flowSecret: string;
  /** 身份提供方回调携带的 iss（RFC 9207） */
  iss?: string;
}

/** 验证码信息 */
export interface CaptchaInfo {
  /** 验证码缓存key */
  captchaKey: string;
  /** 验证码图片Base64字符串 */
  captchaBase64: string;
}

export interface RouteVO {
  /** 子路由列表 */
  children: RouteVO[];
  /** 组件路径 */
  component?: string;
  /** 路由属性 */
  meta?: Meta;
  /** 路由名称 */
  name?: string;
  /** 路由路径 */
  path?: string;
  /** 跳转链接 */
  redirect?: string;
}

export interface Meta {
  /** 【目录】只有一个子路由是否始终显示 */
  alwaysShow?: boolean;
  /** 是否固定页签 */
  affix?: boolean;
  /** 当前路由激活的菜单项 */
  activeMenu?: string;
  /** 面包屑中是否显示 */
  breadcrumb?: boolean;
  /** 稳定缓存键 */
  cacheKey?: string;
  /** 是否按 query 维度区分缓存实例 */
  cacheByQuery?: boolean | number | string;
  /** 仅按指定 query 键区分缓存实例 */
  cacheQueryKeys?: string[] | string;
  /** 是否隐藏(true-是 false-否) */
  hidden?: boolean;
  /** ICON */
  icon?: string;
  /** 【菜单】是否开启页面缓存 */
  keepAlive?: boolean;
  /** 布局覆盖 */
  layout?: "left" | "top" | "mix" | "double";
  /** 附加参数 */
  params?: Record<string, unknown>;
  /** 路由级权限（页面访问语义） */
  perms?: string[] | string;
  /** 兼容旧字段 */
  permissions?: string[] | string;
  /** 路由级角色（页面访问语义） */
  roles?: string[] | string;
  /** 路由title */
  title?: string;
}
