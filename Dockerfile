# Stage 1: Build Excalidraw frontend static assets
FROM node:20-slim AS frontend-builder
WORKDIR /app

RUN apt-get update && apt-get install -y --no-install-recommends git ca-certificates \
    && rm -rf /var/lib/apt/lists/* \
    && git clone --depth 1 https://github.com/excalidraw/excalidraw.git ./excalidraw

RUN corepack enable && corepack prepare pnpm@9.15.4 --activate \
    && cd excalidraw \
    && pnpm install --frozen-lockfile \
    && cd excalidraw-app \
    && DISABLE_VITE_CHECKER=true pnpm build:app:docker

# Stage 2: Build Go backend with embedded frontend assets
FROM golang:1.24-alpine AS backend-builder
RUN apk update && apk add --no-cache git
WORKDIR /app

ARG TARGETOS
ARG TARGETARCH

COPY go.mod go.sum ./
RUN go mod download

COPY . .
COPY --from=frontend-builder /app/excalidraw/excalidraw-app/build ./frontend/

RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH:-amd64} go build -ldflags="-s -w" -o main .

# Stage 3: Minimal production runtime
FROM alpine:latest
RUN apk --no-cache add ca-certificates
WORKDIR /app

COPY --from=backend-builder /app/main .

ENV PORT=3002
EXPOSE 3002

CMD ["./main"]