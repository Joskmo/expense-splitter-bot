FROM golang:1.27.5-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY internal ./internal
COPY cmd ./cmd
RUN CGO_ENABLED=1 go build -mod=readonly -trimpath -o /bot ./cmd/bot

FROM debian:bookworm-slim
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /bot /usr/local/bin/bot
RUN install -d -o 10001 -g 10001 -m 0700 /data
USER 10001:10001
ENTRYPOINT ["/usr/local/bin/bot"]
