# The gateway, the demo's mock model provider, the demo seed and the
# playground API, in one small image. Build from the repository root:
#   docker build -t aigov .

# 1. The dashboard (web/): built to web/dist, embedded into the gateway.
FROM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# 2. The Go programs, as static binaries.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN for cmd in gateway mockllm demo-seed bench; do \
      CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/$cmd ./cmd/$cmd || exit 1; \
    done && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/playground-api ./playground/api

# 3. The image: no shell, no package manager, not root. Only the
# binaries and the policies.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ /usr/local/bin/
COPY policies /policies
ENV POLICY_DIR=/policies \
    GATEWAY_ADDR=:8080
EXPOSE 8080 9091
USER nonroot
ENTRYPOINT ["/usr/local/bin/gateway"]
