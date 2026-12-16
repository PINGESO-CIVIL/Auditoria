# Go 1.26.12, etapa de compilación Alpine 3.23.7
FROM golang:1.26.12-alpine3.24@sha256:331a6c8bb44067c328e5bf9b1dece056b1583432ece8f14fd160166c12fc98ef AS toolchain
FROM alpine:3.23.7@sha256:ff7f0c727dd796aa36787bfcd9a64bf35a6ce72a73451b3359fde849b6703d63 AS build
COPY --from=toolchain /usr/local/go /usr/local/go
ENV PATH="/usr/local/go/bin:${PATH}"

WORKDIR /app

# Copiar archivos de dependencias desde apps/api
COPY apps/api/go.mod apps/api/go.sum ./
RUN go mod download

# Copiar el código fuente y compilar
COPY apps/api/ ./
COPY contracts/openapi.yaml /app/contracts/openapi.yaml
# Datos de zonas incluidos en la distribución Go fijada.
RUN mkdir -p /tmp/zoneinfo && unzip -q /usr/local/go/lib/time/zoneinfo.zip -d /tmp/zoneinfo
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -ldflags="-X auditoria/controllers.Version=${VERSION}" -o /app/auditoria-api ./cmd/api

# Runtime ligero
# alpine 3.23.7
FROM alpine:3.23.7@sha256:ff7f0c727dd796aa36787bfcd9a64bf35a6ce72a73451b3359fde849b6703d63
WORKDIR /app
RUN apk update && apk upgrade --no-cache && \
    addgroup -S nonroot -g 10001 && adduser -S nonroot -G nonroot -u 10001
COPY --from=build --chown=10001:10001 /app/auditoria-api /app/auditoria-api
COPY --from=build --chown=10001:10001 /app/contracts /app/contracts
COPY --from=build /tmp/zoneinfo /usr/share/zoneinfo

USER 10001:10001
EXPOSE 8080
CMD ["/app/auditoria-api"]
