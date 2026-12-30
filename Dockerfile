# syntax=docker/dockerfile:1
# Generic for every Go service. pawcore/deploy.sh fills the ARG values.
ARG GO_VERSION=1.26.11
FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-alpine AS build
ARG TARGETOS TARGETARCH
ARG MAIN_PKG=.
ARG RUNTIME_FILES=""
RUN apk add --no-cache git ca-certificates
WORKDIR /src
ENV CGO_ENABLED=0

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    GOOS=$TARGETOS GOARCH=$TARGETARCH go build -mod=mod -trimpath -ldflags="-s -w" -o /out/server $MAIN_PKG \
 && mkdir -p /out/data \
 && for f in $RUNTIME_FILES; do cp -r --parents "$f" /out/ || exit 1; done

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata \
 && adduser -D -H -u 65532 app
WORKDIR /app
COPY --from=build /out/ /app/
# a new volume inherits the owner of this folder
RUN chown -R app:app /app/data
USER app
ENTRYPOINT ["/app/server"]
