# 환경 변수는 빌드할 때 필요 없고 실행할 때 읽는다.
FROM node:24-slim AS build
WORKDIR /app
ENV NEXT_TELEMETRY_DISABLED=1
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
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1
COPY --from=build --chown=node:node /app/package.json /app/next.config.ts ./
COPY --from=build --chown=node:node /app/node_modules node_modules
COPY --from=build --chown=node:node /app/public public
COPY --from=build --chown=node:node /app/.next .next
# 쿠버네티스가 root가 아닌지 확인하려면 이름 대신 번호여야 한다. node 사용자다.
USER 1000
EXPOSE 3000
# 앞에 있는 Traefik은 쉬는 연결을 90초 동안 다시 쓴다. 기본값 5초로 먼저 끊으면 그 순간의 요청이 502가 된다(ADR-0039).
CMD ["node_modules/.bin/next", "start", "--keepAliveTimeout", "95000"]
