# syntax=docker/dockerfile:1

FROM golang:1.27-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/api    ./cmd/api \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/admin  ./cmd/admin

# Alpine en vez de distroless: Railway ejecuta preDeployCommand y startCommand
# con /bin/sh, que distroless no incluye. Añade ~10 MB.
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata && adduser -D -H -u 10001 app
WORKDIR /app
COPY --from=build /out/api    /app/api
COPY --from=build /out/worker /app/worker
COPY --from=build /out/admin  /app/admin
USER app
EXPOSE 8080
# CMD (no ENTRYPOINT) para que Railway y docker puedan sobrescribirlo con
# /app/worker o /app/admin sin quedar prefijados por /app/api.
CMD ["/app/api"]
