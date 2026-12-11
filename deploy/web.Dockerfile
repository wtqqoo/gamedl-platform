# 网页：买家端（uni-app H5）和后台（console）打包后由 Caddy 提供，Caddy 同时把 /api 转给后端并自动申请 HTTPS 证书。
# 构建上下文是仓库根目录：docker build -f deploy/web.Dockerfile .
FROM node:22-bookworm AS buyer
# 国内服务器构建时传 --build-arg NPM_REGISTRY=https://registry.npmmirror.com（deploy/.env 里设置）
ARG NPM_REGISTRY=https://registry.npmjs.org
ENV npm_config_registry=$NPM_REGISTRY
WORKDIR /app/buyer-app
COPY buyer-app/package.json buyer-app/package-lock.json ./
RUN npm ci
COPY buyer-app/ ./
RUN npm run build:h5

FROM node:22-bookworm AS console
ARG NPM_REGISTRY=https://registry.npmjs.org
ENV npm_config_registry=$NPM_REGISTRY
WORKDIR /app/console
COPY console/package.json console/package-lock.json ./
RUN npm ci
COPY console/ ./
RUN npm run build

FROM caddy:2.8.4-alpine
COPY deploy/Caddyfile /etc/caddy/Caddyfile
COPY --from=buyer /app/buyer-app/dist/build/h5 /srv/buyer
COPY --from=console /app/console/dist /srv/console
