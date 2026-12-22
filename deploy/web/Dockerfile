# syntax=docker/dockerfile:1
# Образ сайта: сборка SPA и отдача через nginx. Контекст сборки — корень репозитория;
# что в него попадает — Dockerfile.dockerignore рядом.

FROM node:26-alpine AS build
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM nginxinc/nginx-unprivileged:1.31-alpine
# Подставляется только API_UPSTREAM: иначе envsubst заменил бы и переменные самого nginx,
# окажись в окружении контейнера одноимённые. Значения по умолчанию нет намеренно: порт
# API задаётся в .env, и угаданный разошёлся бы с ним молча.
ENV NGINX_ENVSUBST_FILTER=^API_UPSTREAM$
COPY deploy/web/nginx.conf.template /etc/nginx/templates/default.conf.template
COPY deploy/web/security-headers.conf /etc/nginx/security-headers.conf
COPY --from=build /src/web/dist/ /usr/share/nginx/html/
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --retries=3 CMD wget -q -O /dev/null http://127.0.0.1:8080/ || exit 1
