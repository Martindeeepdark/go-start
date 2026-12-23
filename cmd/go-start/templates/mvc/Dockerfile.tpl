ARG GO_IMAGE=golang:1.25
ARG RUNTIME_IMAGE=alpine:3.21
FROM ${GO_IMAGE} AS build
WORKDIR /src
COPY . .
RUN go mod tidy
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM ${RUNTIME_IMAGE}
WORKDIR /app
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/server ./server
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["./server"]
