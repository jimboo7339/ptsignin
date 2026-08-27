# 来自Trae: 多阶段构建 Dockerfile,构建 Go 二进制并打包到最小镜像
# 语法阶段:指定 BuildKit 语法 来自Trae
# syntax=docker/dockerfile:1

# ============ 构建阶段 ============
FROM golang:1.22-alpine AS builder

# 安装 ca-certificates(签到需 HTTPS 请求,部分镜像缺证书) 来自Trae
RUN apk add --no-cache ca-certificates git

WORKDIR /src

# 先拷 go.mod 利用缓存 来自Trae
COPY go.mod ./
RUN go mod download

# 拷全部源码 来自Trae
COPY . .

# CGO 禁用,静态编译,Linux 平台 来自Trae
ENV CGO_ENABLED=0 GOOS=linux GOARCH=amd64
RUN go build -trimpath -ldflags="-s -w" -o /out/ptsignin .

# ============ 运行阶段 ============
FROM alpine:3.20

# ca-certificates + tzdata(定时任务需时区) 来自Trae
RUN apk add --no-cache ca-certificates tzdata && \
    adduser -D -u 1000 app

# 拷贝二进制 来自Trae
COPY --from=builder /out/ptsignin /usr/local/bin/ptsignin

# 数据目录 来自Trae
RUN mkdir -p /data && chown app:app /data
USER app
VOLUME ["/data"]

EXPOSE 8080

ENTRYPOINT ["ptsignin"]
CMD ["-addr", ":8080", "-data", "/data"]
