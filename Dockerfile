# Three stages: build the React app, build the Go binary with the app embedded,
# then copy only the binary into a tiny image. Build tools never ship to production.

# ---- 1. Frontend ----
FROM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
# vite.config.ts writes to ../backend/internal/platform/webui/dist
RUN mkdir -p ../backend/internal/platform/webui/dist && npm run build

# ---- 2. Backend ----
FROM golang:1.27-alpine AS build
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
COPY --from=web /src/backend/internal/platform/webui/dist ./internal/platform/webui/dist
# CGO off => a fully static binary that runs on a distroless base with no libc.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /server ./cmd/server

# ---- 3. Runtime ----
# distroless: no shell, no package manager — far less for an attacker to use.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /server /server
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/server"]
