# The build stage runs on the builder's platform and cross-compiles (pure Go).
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
WORKDIR /src
RUN go install github.com/a-h/templ/cmd/templ@v0.3.1020
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG GIT_SHA=dev TARGETOS TARGETARCH
RUN templ generate ./views/... && CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w -X main.commit=${GIT_SHA}" -o /out/skrewscore .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/skrewscore /skrewscore
ENV DB_PATH=/app/data/skrewscore.db ADDR=:3200
# 1001: the owner of the app data dir on the pantheon host.
USER 1001:1001
VOLUME /app/data
EXPOSE 3200
ENTRYPOINT ["/skrewscore"]
