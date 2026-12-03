# golang 1.26.11-alpine3.23
FROM golang:1.26.11-alpine3.23@sha256:23f198931d4bd83b4f5a613bd75656257ae8bf832dcbc2db80e1050b5219ca2a AS build

WORKDIR /app

# Copiar archivos de dependencias desde apps/api
COPY apps/api/go.mod apps/api/go.sum ./
RUN go mod download

# Copiar el código fuente y compilar
COPY apps/api/ ./
COPY contracts/openapi.yaml /app/contracts/openapi.yaml
RUN CGO_ENABLED=0 go build -o /app/auditoria-api ./cmd/api

# Runtime ligero
# alpine 3.23.7
FROM alpine:3.23.7@sha256:ff7f0c727dd796aa36787bfcd9a64bf35a6ce72a73451b3359fde849b6703d63
WORKDIR /app
RUN apk update && apk upgrade --no-cache && \
    addgroup -S nonroot -g 10001 && adduser -S nonroot -G nonroot -u 10001
COPY --from=build --chown=10001:10001 /app/auditoria-api /app/auditoria-api
COPY --from=build --chown=10001:10001 /app/contracts /app/contracts

USER 10001:10001
EXPOSE 8080
CMD ["/app/auditoria-api"]
