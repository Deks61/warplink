FROM golang:1.24-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/warplink-server ./cmd/warplink-server

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
COPY --from=builder /out/warplink-server /usr/local/bin/warplink-server
EXPOSE 8080/tcp 51820/udp
ENTRYPOINT ["/usr/local/bin/warplink-server"]
CMD ["-http", ":8080", "-udp", ":51820"]
