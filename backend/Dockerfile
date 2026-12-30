FROM golang:1.26-alpine AS builder

WORKDIR /src
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /out/studyflow-server ./cmd/server

FROM alpine:latest
RUN apk add --no-cache ca-certificates tzdata wget poppler-utils
ENV TZ=Asia/Shanghai
WORKDIR /app
COPY --from=builder /out/studyflow-server /app/studyflow-server
RUN mkdir -p /app/data/runtime /app/data/seed /app/uploads

EXPOSE 8080
ENTRYPOINT ["/app/studyflow-server"]
