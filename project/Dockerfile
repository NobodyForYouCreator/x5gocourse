FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /order-service ./cmd/api

FROM alpine:3.23
RUN adduser -D app
COPY --from=build /order-service /usr/local/bin/order-service
USER app
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/order-service"]
