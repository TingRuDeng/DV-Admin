# 生产前端镜像：Node 24 + pnpm 构建，Nginx 同源托管 SPA 并反代后端。
FROM node:24-bookworm-slim AS build
ENV HUSKY=0 CI=1 npm_config_yes=true
RUN npm install -g pnpm@11.21.0
WORKDIR /app
COPY frontend/package.json frontend/pnpm-lock.yaml frontend/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY frontend/ ./
RUN pnpm run build

FROM nginx:alpine
COPY deploy/nginx/nginx.conf.template /etc/nginx/dv-admin/nginx.conf.template
COPY deploy/nginx/render-nginx-conf.sh /docker-entrypoint.d/10-render-nginx-conf.sh
RUN chmod 0755 /docker-entrypoint.d/10-render-nginx-conf.sh
COPY --from=build /app/dist /usr/share/nginx/html
