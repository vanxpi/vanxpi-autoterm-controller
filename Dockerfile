# Cross-compile on the build platform: the compiler always runs natively
# (no QEMU), Go targets TARGETOS/TARGETARCH for the final image.
FROM --platform=$BUILDPLATFORM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=docker
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build \
    -ldflags "-X github.com/vanxpi/vanxpi-autoterm-controller/internal/version.Version=${VERSION}" \
    -o /out/vanxpi-autoterm-controller ./

FROM alpine:3.21
COPY --from=build /out/vanxpi-autoterm-controller /usr/local/bin/vanxpi-autoterm-controller
# No config file is baked in; configure via env (MQTT_BROKER, DEVICE_MODE,
# SERIAL_PORT, LOG_LEVEL, LOG_FORMAT) or mount config.yml into /app.
WORKDIR /app
ENTRYPOINT ["/usr/local/bin/vanxpi-autoterm-controller"]
