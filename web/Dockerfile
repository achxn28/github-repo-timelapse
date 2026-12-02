FROM node:24.23.0-bookworm-slim AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY next.config.ts tsconfig.json postcss.config.mjs ./
COPY app ./app
COPY components ./components
ARG TIMELAPSE_API_ORIGIN=http://api:8080
ENV TIMELAPSE_API_ORIGIN=${TIMELAPSE_API_ORIGIN} NEXT_TELEMETRY_DISABLED=1
RUN npm run build && npm prune --omit=dev && rm -rf .next/cache

FROM node:24.23.0-bookworm-slim
WORKDIR /app
ARG TIMELAPSE_API_ORIGIN=http://api:8080
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1 TIMELAPSE_API_ORIGIN=${TIMELAPSE_API_ORIGIN}
COPY --from=build --chown=node:node /app/package.json /app/next.config.ts ./
COPY --from=build --chown=node:node /app/node_modules ./node_modules
COPY --from=build --chown=node:node /app/.next ./.next
USER node
EXPOSE 3000
CMD ["node", "node_modules/next/dist/bin/next", "start", "--hostname", "0.0.0.0", "--port", "3000"]
