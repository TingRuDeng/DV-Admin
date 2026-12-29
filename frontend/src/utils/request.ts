import axios, { type InternalAxiosRequestConfig, type AxiosResponse } from "axios";
import qs from "qs";
import { ApiCodeEnum } from "@/enums/api/code-enum";
import { AuthStorage, redirectToLogin } from "@/utils/auth";
import { useTokenRefresh } from "@/composables/auth/useTokenRefresh";
import { authConfig } from "@/settings";
import { normalizeApiErrorEnvelope } from "@/utils/api-error";
import { createLogger } from "@/utils/logger";

declare module "axios" {
  export interface AxiosRequestConfig {
    /** 为 true 时由调用方自行展示错误，拦截器只记录并拒绝。 */
    skipErrorMessage?: boolean;
  }
}

// 初始化token刷新组合式函数
const { refreshTokenAndRetry } = useTokenRefresh();

// 获取 API 版本前缀
const apiVersion = import.meta.env.VITE_APP_API_VERSION;
const requestLogger = createLogger("request");

/**
 * 创建 HTTP 请求实例
 */
const httpRequest = axios.create({
  baseURL: import.meta.env.VITE_APP_BASE_API,
  timeout: 50000,
  headers: { "Content-Type": "application/json;charset=utf-8" },
  paramsSerializer: (params) => qs.stringify(params),
});

/**
 * 请求拦截器 - 添加 Authorization 头
 */
httpRequest.interceptors.request.use(
  (config: InternalAxiosRequestConfig) => {
    const accessToken = AuthStorage.getAccessToken();

    // 如果 Authorization 设置为 no-auth，则不携带 Token
    if (config.headers.Authorization !== "no-auth" && accessToken) {
      config.headers.Authorization = `Bearer ${accessToken}`;
    } else {
      delete config.headers.Authorization;
    }

    // 自动添加版本前缀
    if (apiVersion && config.url?.startsWith("/api/") && !config.url.includes(`/${apiVersion}/`)) {
      config.url = config.url.replace("/api/", `/api/${apiVersion}/`);
    }

    return config;
  },
  (error) => {
    requestLogger.error("请求拦截器异常:", error);
    return Promise.reject(error);
  }
);

type AxiosResponseInterceptor = NonNullable<
  Parameters<typeof httpRequest.interceptors.response.use>[0]
>;

const REFRESH_TOKEN_ENDPOINT = "/oauth/refresh-token/";

function isRefreshTokenRequest(config: { url?: string } | undefined): boolean {
  return Boolean(config?.url?.includes(REFRESH_TOKEN_ENDPOINT));
}

async function readJsonErrorPayload(response: AxiosResponse): Promise<unknown> {
  const payload = response.data as unknown;
  const isBlob = typeof Blob !== "undefined" && payload instanceof Blob;
  const isArrayBuffer = typeof ArrayBuffer !== "undefined" && payload instanceof ArrayBuffer;
  if (!isBlob && !isArrayBuffer) {
    return payload;
  }

  const contentType = String(response.headers?.["content-type"] ?? "");
  const blobType = isBlob ? payload.type : "";
  if (!`${contentType} ${blobType}`.includes("application/json")) {
    return payload;
  }

  try {
    const text =
      payload instanceof Blob
        ? await payload.text()
        : new TextDecoder().decode(payload as ArrayBuffer);
    return JSON.parse(text) as unknown;
  } catch {
    return payload;
  }
}

function handleBusinessResponse(response: AxiosResponse<ApiResponse<unknown>>) {
  // 如果响应是二进制数据，则直接返回response对象（用于文件下载、Excel导出、图片显示等）
  if (response.config.responseType === "blob" || response.config.responseType === "arraybuffer") {
    return response;
  }

  // 新增：处理204状态码（无内容）的DELETE请求
  if (response.status === 204 && response.config.method?.toUpperCase() === "DELETE") {
    // 返回模拟的成功响应数据
    return { success: true };
  }

  const { code, data } = response.data || {}; // 增加空对象默认值防止解构错误

  // 请求成功
  if (code === ApiCodeEnum.SUCCESS) {
    return data;
  }

  // 业务错误
  const errorEnvelope = normalizeApiErrorEnvelope(response.data, "系统出错");
  if (!response.config.skipErrorMessage) {
    ElMessage.error(errorEnvelope.message);
  }
  return Promise.reject(new Error(errorEnvelope.message));
}

/**
 * 响应拦截器 - 统一处理响应和错误
 */
httpRequest.interceptors.response.use(
  // Axios 类型定义不表达业务 data 解包，这里只在注册点适配拦截器签名。
  handleBusinessResponse as unknown as AxiosResponseInterceptor,
  async (error) => {
    requestLogger.error("响应拦截器异常:", error);

    const { config, response } = error;

    // 网络错误或服务器无响应
    if (!response) {
      if (!config?.skipErrorMessage) {
        ElMessage.error("网络连接失败，请检查网络设置");
      }
      return Promise.reject(error);
    }

    // 下载等二进制请求遇到鉴权失败时响应体是 Blob 包裹的 JSON，先还原才能走刷新重试分支。
    const responseData = (await readJsonErrorPayload(response)) as ApiResponse | undefined;
    const errorEnvelope = normalizeApiErrorEnvelope(responseData, "请求失败");
    const code = errorEnvelope.code;
    const refreshTokenRequest = isRefreshTokenRequest(config);

    switch (code) {
      case ApiCodeEnum.ACCESS_TOKEN_INVALID: {
        if (refreshTokenRequest) {
          // 刷新接口自身 40001 交由 useTokenRefresh 结束等待队列后单次跳转，避免重复提示。
          return Promise.reject(new Error("Refresh token request rejected access token"));
        }
        if (authConfig.enableTokenRefresh) {
          // 启用了token刷新，尝试刷新
          return refreshTokenAndRetry(config, httpRequest);
        } else {
          // 未启用刷新时直接跳转登录页。
          await redirectToLogin("登录已过期");
          const accessTokenError = normalizeApiErrorEnvelope(responseData, "Access Token Invalid");
          return Promise.reject(new Error(accessTokenError.message));
        }
      }

      case ApiCodeEnum.REFRESH_TOKEN_INVALID: {
        if (refreshTokenRequest) {
          // 刷新接口自身 40002 交由 useTokenRefresh 统一跳转。
          return Promise.reject(new Error("Refresh token request rejected refresh token"));
        }
        // Refresh Token 过期，跳转登录页
        await redirectToLogin("登录已过期");
        const refreshTokenError = normalizeApiErrorEnvelope(responseData, "Refresh Token Invalid");
        return Promise.reject(new Error(refreshTokenError.message));
      }

      default: {
        requestLogger.error("响应业务错误:", response.data);
        if (!config?.skipErrorMessage) {
          ElMessage.error(errorEnvelope.message);
        }
        const httpError = new Error(errorEnvelope.message) as Error & {
          status?: number;
          response?: unknown;
        };
        // 保留 HTTP 状态，页面可以区分能力不支持和普通业务失败。
        httpError.status = response.status;
        httpError.response = response;
        return Promise.reject(httpError);
      }
    }
  }
);

export default httpRequest;
