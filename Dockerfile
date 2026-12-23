# Frontend and Go binary are built on the build machine's own platform and
# cross-compiled, which is much faster than emulating the target platform.
FROM --platform=$BUILDPLATFORM node:26-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
ARG VERSION=dev
COPY web/ ./
RUN VERSION=$VERSION npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS TARGETARCH VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /tagebuch ./cmd/tagebuch

FROM alpine:3.25
LABEL org.opencontainers.image.source=https://github.com/praetorianer777/tagebuch
RUN apk add --no-cache tzdata ca-certificates && adduser -D -u 1000 tagebuch \
    && mkdir /data && chown tagebuch /data
COPY --from=build /tagebuch /usr/local/bin/tagebuch
USER tagebuch
ENV TAGEBUCH_DATA_DIR=/data TAGEBUCH_LISTEN_ADDR=:8093
VOLUME /data
EXPOSE 8093
ENTRYPOINT ["tagebuch"]
