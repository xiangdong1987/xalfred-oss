# 构建：在 server 目录下 docker build -t xalfred-server .（发版由 .github/workflows/server-image.yml 完成）
FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/xalfred ./cmd/xalfred

FROM gcr.io/distroless/static-debian12:nonroot
ARG RELEASE_SHA=
ARG RELEASE_VERSION=dev
ENV RELEASE_SHA=${RELEASE_SHA} RELEASE_VERSION=${RELEASE_VERSION}
COPY --from=build /out/xalfred /xalfred
EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=5s --retries=5 CMD ["/xalfred", "healthcheck"]
ENTRYPOINT ["/xalfred"]
