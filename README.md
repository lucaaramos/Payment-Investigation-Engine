# Payment Investigation Engine

Backend API en Go para investigar, correlacionar y diagnosticar transferencias financieras consultando múltiples fuentes de información.

## Cómo funciona

Cuando se inicia una investigación para una transferencia:

1. **Lectura interna**: Obtiene la transferencia y sus referencias externas conocidas desde PostgreSQL.
2. **Consulta concurrente**: Consulta en paralelo a las fuentes habilitadas (`internal`, `provider_a`, `provider_b`) respetando límites de concurrencia y timeouts por fuente.
3. **Correlación**: Compara referencias, montos (representados como enteros en unidades menores) y monedas entre el registro interno y cada fuente externa.
4. **Diagnóstico**: El motor de reglas evalúa los resultados y emite un código de diagnóstico (`CONFIRMED`, `PENDING`, `NOT_FOUND`, `INCONSISTENT`, `INCONCLUSIVE` o `PARTIAL`), junto con evidencia por fuente y limitaciones detectadas.
5. **Auditoría**: Persiste la investigación, los resultados por fuente y la línea de tiempo de eventos en PostgreSQL.

## Stack y arquitectura

- **Lenguaje**: Go 1.25
- **Framework HTTP**: Fiber v3
- **Base de datos**: PostgreSQL 16 (`pgx/v5`)
- **Arquitectura**: Monolito modular / hexagonal (dominio puro, aplicación, puertos y adaptadores)
- **Observabilidad**: `slog` en formato JSON, `X-Correlation-ID` / `X-Request-ID`, definiciones de métricas Prometheus

## Estructura del proyecto

```text
payment-investigation-engine/
├── cmd/api/                 # Punto de entrada de la API
├── docs/
│   ├── adr/                 # Architecture Decision Records
│   └── swagger.yml          # Especificación OpenAPI 3.0.3 de los endpoints
├── internal/
│   ├── domain/              # Entidades, value objects y reglas de negocio
│   ├── application/         # Casos de uso (orquestación)
│   ├── ports/               # Interfaces (puertos)
│   ├── adapters/            # Implementaciones (adaptadores)
│   │   ├── http/fiber/      # Servidor, handlers y middleware Fiber v3
│   │   ├── sources/         # Adaptadores de fuentes (httpclient, httpprovider, internal, provider_a, provider_b)
│   │   └── persistence/     # Repositorios PostgreSQL
│   └── platform/            # Configuración y observabilidad
├── migrations/              # Migraciones SQL versionadas
├── scripts/seed/            # Script para poblar datos de prueba
└── tests/                   # Tests de integración y concurrencia
```

## Requisitos previos

- Go 1.25+
- PostgreSQL 16+
- Docker y Docker Compose (opcional, recomendado para entorno local)

## Inicio rápido

### Con Docker Compose (recomendado)

```bash
# Levantar PostgreSQL y la API (las migraciones se aplican automáticamente al inicializar Postgres)
make docker-up

# Sembrar transferencias de prueba
make seed

# La API quedará disponible en http://localhost:8080
```

### Local (sin Docker)

```bash
# Configurar variables de entorno (también soporta archivo .env)
export DB_HOST=localhost
export DB_PORT=5432
export DB_USER=postgres
export DB_PASSWORD=postgres
export DB_NAME=payment_investigation

# Ejecutar migraciones
psql -h localhost -U postgres -d payment_investigation -f migrations/000001_initial_schema.sql

# Sembrar datos de prueba
make seed

# Ejecutar la aplicación
make run
```

## Documentación de la API (OpenAPI / Swagger)

La especificación completa de los endpoints, parámetros, esquemas de respuesta y códigos de error se encuentra en [`docs/swagger.yml`](docs/swagger.yml).

### Resumen de endpoints

| Método | Ruta | Descripción | Respuesta exitosa |
|--------|------|-------------|-------------------|
| `GET` | `/healthz` | Liveness probe | `200 OK` |
| `GET` | `/readyz` | Readiness probe | `200 OK` |
| `GET` | `/api/v1/transfers/:transferID` | Consultar una transferencia | `200 OK` |
| `POST` | `/api/v1/transfers/:transferID/investigations` | Ejecutar una nueva investigación | `201 Created` |
| `GET` | `/api/v1/transfers/:transferID/investigations` | Listar historial paginado (`limit`, `offset`) | `200 OK` |
| `GET` | `/api/v1/investigations/:investigationID` | Obtener detalle con resultados por fuente y eventos | `200 OK` |

### Cabeceras de trazabilidad y errores

- Todas las rutas aceptan y devuelven `X-Correlation-ID` y `X-Request-ID` (si no se envían, se genera un UUID automáticamente).
- Los errores responden con el formato estándar:

```json
{
  "error": {
    "code": "TRANSFER_NOT_FOUND",
    "message": "Transfer not found"
  }
}
```

### Ejemplos de uso

```bash
# Consultar una transferencia
curl http://localhost:8080/api/v1/transfers/<TRANSFER_ID>

# Iniciar una investigación
curl -X POST http://localhost:8080/api/v1/transfers/<TRANSFER_ID>/investigations \
  -H "X-Correlation-ID: mi-correlation-id"

# Consultar el detalle de una investigación (incluye source_results y events)
curl http://localhost:8080/api/v1/investigations/<INVESTIGATION_ID>

# Consultar el historial de investigaciones de una transferencia
curl "http://localhost:8080/api/v1/transfers/<TRANSFER_ID>/investigations?limit=10&offset=0"
```

## Códigos de diagnóstico

| Código | Descripción |
|--------|-------------|
| `CONFIRMED` | Evidencia suficiente de confirmación con correlación confiable |
| `PENDING` | Existe evidencia de operación pendiente sin confirmación ni rechazo |
| `NOT_FOUND` | Ninguna fuente encontró la operación |
| `INCONSISTENT` | Discrepancias, rechazo confirmado o estados contradictorios |
| `INCONCLUSIVE` | Evidencia insuficiente para concluir |
| `PARTIAL` | Investigación incompleta debido a errores técnicos en fuentes |

## Variables de entorno

| Variable | Default | Descripción |
|----------|---------|-------------|
| `APP_ENV` | `development` | Entorno de ejecución |
| `LOG_LEVEL` | `info` | Nivel de log (`debug`, `info`, `warn`, `error`) |
| `HTTP_HOST` | `0.0.0.0` | Host del servidor HTTP |
| `HTTP_PORT` | `8080` | Puerto del servidor HTTP |
| `HTTP_READ_TIMEOUT` | `10s` | Timeout de lectura HTTP |
| `HTTP_WRITE_TIMEOUT` | `10s` | Timeout de escritura HTTP |
| `HTTP_IDLE_TIMEOUT` | `60s` | Timeout de conexiones inactivas |
| `HTTP_BODY_LIMIT` | `1048576` | Límite de tamaño de body (1MB) |
| `DB_HOST` | `localhost` | Host PostgreSQL |
| `DB_PORT` | `5432` | Puerto PostgreSQL |
| `DB_USER` | `postgres` | Usuario PostgreSQL |
| `DB_PASSWORD` | `postgres` | Password PostgreSQL |
| `DB_NAME` | `payment_investigation` | Nombre de la base de datos |
| `DB_SSL_MODE` | `disable` | Modo SSL de PostgreSQL |
| `DB_MAX_CONNS` | `20` | Máximo de conexiones en el pool |
| `DB_MIN_CONNS` | `2` | Mínimo de conexiones en el pool |
| `SOURCE_INTERNAL_ENABLED` | `true` | Habilita la fuente interna |
| `SOURCE_INTERNAL_TIMEOUT` | `2s` | Timeout de la fuente interna |
| `SOURCE_PROVIDER_A_ENABLED` | `true` | Habilita el adaptador Provider A |
| `SOURCE_PROVIDER_A_MODE` | `mock` | Modo de Provider A (`mock` o `http`) |
| `SOURCE_PROVIDER_A_TIMEOUT` | `5s` | Timeout de Provider A |
| `SOURCE_PROVIDER_A_BASE_URL` | `http://localhost:9001` | URL base de Provider A |
| `SOURCE_PROVIDER_A_AUTH_TYPE` | `bearer` | Tipo de autenticación HTTP (`none`, `bearer`, `api_key`) |
| `SOURCE_PROVIDER_A_API_KEY` | `""` | Token/API Key para Provider A en modo `http` |
| `SOURCE_PROVIDER_A_MAX_RETRIES` | `2` | Cantidad máxima de reintentos en errores transitorios (`429`/`5xx`/red) |
| `SOURCE_PROVIDER_A_RETRY_BACKOFF` | `200ms` | Backoff inicial para reintentos de Provider A |
| `SOURCE_PROVIDER_B_ENABLED` | `true` | Habilita el adaptador Provider B |
| `SOURCE_PROVIDER_B_MODE` | `mock` | Modo de Provider B (`mock` o `http`) |
| `SOURCE_PROVIDER_B_TIMEOUT` | `5s` | Timeout de Provider B |
| `SOURCE_PROVIDER_B_BASE_URL` | `http://localhost:9002` | URL base de Provider B |
| `SOURCE_PROVIDER_B_AUTH_TYPE` | `bearer` | Tipo de autenticación HTTP (`none`, `bearer`, `api_key`) |
| `SOURCE_PROVIDER_B_API_KEY` | `""` | Token/API Key para Provider B en modo `http` |
| `SOURCE_PROVIDER_B_MAX_RETRIES` | `2` | Cantidad máxima de reintentos en errores transitorios (`429`/`5xx`/red) |
| `SOURCE_PROVIDER_B_RETRY_BACKOFF` | `200ms` | Backoff inicial para reintentos de Provider B |
| `METRICS_ENABLED` | `true` | Habilita configuración de métricas |
| `METRICS_PORT` | `9090` | Puerto reservado para métricas Prometheus |

## Desarrollo

```bash
make build             # Compilar binario en bin/api
make run               # Ejecutar la API localmente
make fmt               # Formatear código
make vet               # Ejecutar go vet
make lint              # Ejecutar golangci-lint
make test              # Tests unitarios
make test-integration  # Tests de integración (requiere PostgreSQL)
make test-coverage     # Reporte de cobertura
make ci                # Pipeline local completo (fmt, vet, lint, test)
```

## Estado actual y notas

- **Proveedores externos (`mock` / `http`)**: `provider_a` y `provider_b` funcionan en modo `mock` por defecto para desarrollo local, y soportan modo `http` mediante la infraestructura base (`httpclient` + `httpprovider`) con reintentos, timeouts, autenticación, trazabilidad (`X-Correlation-ID`) y `RawResponseHash`.
- **Métricas Prometheus**: Las métricas están definidas en `internal/platform/observability/metrics.go`, pero todavía no están expuestas en un servidor HTTP en `cmd/api/main.go`.
- **Tests**: Existen tests unitarios para el motor de diagnóstico/correlación, el cliente HTTP y el adaptador HTTP base; los tests de integración (`tests/integration`) siguen pendientes.

## Decisiones de arquitectura (ADR)

Ver [`docs/adr/`](docs/adr/) para las decisiones de arquitectura documentadas.

## Licencia

MIT
