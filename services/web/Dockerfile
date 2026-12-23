# 로그인 방식은 빌드할 때 정해진다. 새 구조는 oidc만 쓴다.
FROM node:24-slim AS build
WORKDIR /app
ENV NEXT_TELEMETRY_DISABLED=1 WEB_AUTH_MODE=oidc
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY . .
# 실행할 때 next.config.ts를 읽으려면 typescript가 필요해서 그것만 남긴다.
RUN npm run build \
  && mv node_modules/typescript /tmp/typescript \
  && npm prune --omit=dev --no-audit --no-fund \
  && mv /tmp/typescript node_modules/typescript

FROM node:24-slim
WORKDIR /app
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1 WEB_AUTH_MODE=oidc
COPY --from=build --chown=node:node /app/package.json /app/next.config.ts ./
COPY --from=build --chown=node:node /app/node_modules node_modules
COPY --from=build --chown=node:node /app/public public
COPY --from=build --chown=node:node /app/.next .next
USER node
EXPOSE 3000
CMD ["node_modules/.bin/next", "start"]
