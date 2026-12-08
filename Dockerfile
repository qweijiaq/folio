# ---------- 前端构建 ----------
FROM node:22-alpine AS web
# 构建脚本（build-metrics / git-heatmap）按「脚本上一级 = 仓库根」定位 web/dist，
# 所以这里要保留 scripts/ 与 web/ 的同级结构，工作目录放 /app 而不是 /app/web。
WORKDIR /app
ARG NPM_REGISTRY=https://registry.npmjs.org
COPY web/package.json web/package-lock.json ./web/
RUN cd web && npm ci --registry=${NPM_REGISTRY}
COPY web/ ./web/
COPY scripts/ ./scripts/
RUN cd web && npm run build

# ---------- 后端构建 ----------
FROM golang:1.26-alpine AS server
ARG GOPROXY=https://proxy.golang.org,direct
ENV GOPROXY=${GOPROXY}
WORKDIR /src
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
ENV CGO_ENABLED=0
RUN go build -trimpath -ldflags "-s -w" -o /out/folio .

# ---------- 运行镜像 ----------
FROM alpine:3.22
# 版本标签：发布脚本用 --build-arg FOLIO_SHA 注入提交号，回滚时据此认镜像。
ARG FOLIO_SHA=dev
LABEL folio.sha="${FOLIO_SHA}"
# 不再 apk add：CA 证书基础镜像已带，时区数据由 Go 的 time/tzdata 嵌进二进制。
WORKDIR /app
COPY --from=server /out/folio /app/folio
COPY --from=web /app/web/dist /app/web/dist
RUN mkdir -p /app/data/uploads
ENV FOLIO_ADDR=:8080 \
    FOLIO_WEB=/app/web/dist \
    FOLIO_DB=/app/data/folio.db \
    FOLIO_UPLOAD_DIR=/app/data/uploads \
    TZ=Asia/Shanghai
EXPOSE 8080
CMD ["/app/folio"]
