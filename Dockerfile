FROM debian:bookworm-slim AS wrk
RUN apt-get update && apt-get install -y --no-install-recommends wrk && rm -rf /var/lib/apt/lists/*
ENTRYPOINT ["wrk"]

FROM golang:1.26-alpine AS minio-build
RUN CGO_ENABLED=0 go install -ldflags="-s -w" github.com/minio/minio@RELEASE.2025-10-15T17-29-55Z

FROM alpine:3.22 AS minio
RUN apk add --no-cache ca-certificates && mkdir -p /data /etc/minio/certs && chown 65532:65532 /data /etc/minio/certs
COPY --from=minio-build /go/bin/minio /usr/local/bin/minio
USER 65532:65532
EXPOSE 9000 9001
ENTRYPOINT ["/usr/local/bin/minio"]

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/microservice .

FROM alpine:3.22 AS app
RUN apk add --no-cache ca-certificates
COPY --from=build /out/microservice /usr/local/bin/microservice
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/microservice"]
