# Payment Investigation Engine

Backend API para investigar, diagnosticar y conciliar transferencias financieras mediante múltiples fuentes de información.

## Arquitectura

- **Lenguaje**: Go 1.23
- **Framework HTTP**: Fiber v3
- **Base de datos**: PostgreSQL 16
- **Arquitectura**: Monolito modular
- **Observabilidad**: slog (JSON), Prometheus metrics

## Estructura del proyecto

```
payment-investigation-engine/
├── cmd/api/                 # Entry point
├── internal/
│   ├── domain/              # Entidades y reglas de negocio (puro)
│   ├── application/         # Casos de uso (orquestación)
│   ├── ports/               # Interfaces (puertos)
│   ├── adapters/            # Implementaciones (adaptadores)
│   │   ├── http/fiber/      # Handlers, middleware, DTOs
│   │   ├── sources/         # Adaptadores de fuentes
│   │   └── persistence/     # Repositorios PostgreSQL
│   └── platform/            # Config, observabilidad
├── migrations/              # SQL versionado
├── tests/                   # Tests de integración
└── scripts/                 # Scripts de desarrollo
```

## Requisitos previos

- Go 1.23+
- PostgreSQL 16+
- Docker & Docker Compose (opcional)

## Inicio rápido

### Con Docker Compose (recomendado)

```bash
# Levantar servicios
make docker-up

# Ejecutar migraciones (se ejecutan automáticamente al iniciar postgres)

# Sembrar datos de prueba
make seed

# La API estará disponible en http://localhost:8080
# Métricas Prometheus en http://localhost:9090/metrics
```

### Local (sin Docker)

```bash
# Configurar variables de entorno
export DB_HOST=localhost
export DB_PORT=5432
export DB_USER=postgres
export DB_PASSWORD=postgres
export DB_NAME=payment_investigation

# Ejecutar migraciones
psql -h localhost -U postgres -d payment_investigation -f migrations/000001_initial_schema.sql

# Sembrar datos
make seed

# Ejecutar aplicación
make run
```

## Endpoints

### Health

- `GET /healthz` - Liveness probe
- `GET /readyz` - Readiness probe

### Transferencias

- `GET /api/v1/transfers/:transferID` - Consultar transferencia
- `POST /api/v1/transfers/:transferID/investigations` - Iniciar investigación

### Investigaciones

- `GET /api/v1/investigations/:investigationID` - Detalle de investigación
- `GET /api/v1/transfers/:transferID/investigations` - Historial de investigaciones

## Ejemplos de uso

### Consultar una transferencia

```bash
curl http://localhost:8080/api/v1/transfers/<TRANSFER_ID>
```

### Iniciar una investigación

```bash
curl -X POST http://localhost:8080/api/v1/transfers/<TRANSFER_ID>/investigations \
  -H "X-Correlation-ID: mi-correlation-id"
```

### Consultar una investigación

```bash
curl http://localhost:8080/api/v1/investigations/<INVESTIGATION_ID>
```

### Consultar historial

```bash
curl "http://localhost:8080/api/v1/transfers/<TRANSFER_ID>/investigations?limit=10&offset=0"
```

## Códigos de diagnóstico

| Código | Descripción |
|--------|-------------|
| `CONFIRMED` | Evidencia suficiente de confirmación |
| `PENDING` | Existe evidencia de operación pendiente |
| `NOT_FOUND` | Fuentes no encontraron la operación |
| `INCONSISTENT` | Discrepancias o estados contradictorios |
| `INCONCLUSIVE` | Insuficiente evidencia para concluir |
| `PARTIAL` | Investigación incompleta (errores técnicos) |

## Desarrollo

```bash
# Formatear código
make fmt

# Lint
make lint

# Tests unitarios
make test

# Tests de integración
make test-integration

# Cobertura
make test-coverage

# CI completo local
make ci
```

## Variables de entorno

| Variable | Default | Descripción |
|----------|---------|-------------|
| `APP_ENV` | development | Entorno |
| `LOG_LEVEL` | info | Nivel de log (debug, info, warn, error) |
| `HTTP_HOST` | 0.0.0.0 | Host del servidor HTTP |
| `HTTP_PORT` | 8080 | Puerto del servidor HTTP |
| `DB_HOST` | localhost | Host PostgreSQL |
| `DB_PORT` | 5432 | Puerto PostgreSQL |
| `DB_USER` | postgres | Usuario PostgreSQL |
| `DB_PASSWORD` | postgres | Password PostgreSQL |
| `DB_NAME` | payment_investigation | Base de datos |
| `DB_SSL_MODE` | disable | SSL mode PostgreSQL |
| `SOURCE_INTERNAL_TIMEOUT` | 2s | Timeout fuente interna |
| `SOURCE_PROVIDER_A_TIMEOUT` | 5s | Timeout proveedor A |
| `SOURCE_PROVIDER_B_TIMEOUT` | 5s | Timeout proveedor B |

## Decisiones de arquitectura (ADR)

Ver [`docs/adr/`](docs/adr/) para decisiones documentadas.

## Licencia

MIT