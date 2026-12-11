# 构建上下文是仓库根目录（go.mod 里 replace common => ../common）：
#   docker build -f server/deploy/Dockerfile .
FROM golang:1.24 AS build
# 国内服务器构建时传 --build-arg GOPROXY=https://goproxy.cn,direct（deploy/.env 里设置）
ARG GOPROXY=https://proxy.golang.org,direct
ENV GOPROXY=$GOPROXY
WORKDIR /src
COPY common/go.mod common/go.sum common/
COPY server/go.mod server/go.sum server/
RUN cd server && go mod download
COPY common/ common/
COPY server/ server/
RUN cd server && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server
# 本地图片目录（只在开发模式用），要归运行用户 nonroot 所有，挂卷后才能写
RUN mkdir -p /out/data/uploads

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/server /server
COPY --from=build --chown=65532:65532 /out/data /data
EXPOSE 8080
ENTRYPOINT ["/server"]
