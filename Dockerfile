FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,id=screen-manager-mod,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,id=screen-manager-mod,target=/go/pkg/mod \
    --mount=type=cache,id=screen-manager-build,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -o /screen-manager ./cmd/server

FROM alpine:3.24
COPY --from=build /screen-manager /usr/local/bin/screen-manager
USER 10001:10001
EXPOSE 8081
ENTRYPOINT ["screen-manager"]
