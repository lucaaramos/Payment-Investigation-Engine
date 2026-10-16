# ADR 0002: Fiber v3 sin acoplar el dominio

## Contexto
Fiber v3 usa `fasthttp` internamente, sus tipos (`fiber.Ctx`, `fiber.Map`, etc.) no son compatibles con `net/http` estándar. El dominio no debe depender del framework HTTP.

## Decisión
**Separación estricta** entre capa HTTP y dominio:

- **Handlers** (`internal/adapters/http/fiber/handlers/`) - Único lugar con `fiber.Ctx`
- **DTOs** (`internal/adapters/http/fiber/dto/`) - Request/Response HTTP
- **Mappers** - Conversión bidireccional DTO ↔ Domain types
- **Application/Use Cases** - Reciben `context.Context` estándar, tipos de dominio, retornan tipos de dominio + `error`
- **Middleware** - Solo en `internal/adapters/http/fiber/middleware/`

## Reglas
1. ❌ `import "github.com/gofiber/fiber/v3"` en `domain/`, `application/`, `ports/`
2. ❌ Pasar `*fiber.Ctx` a casos de uso, repositorios, adaptadores
3. ❌ Usar `fiber.Map` en tipos de dominio
4. ✅ Handlers: parse → DTO → Use Case → map error → serialize
5. ✅ Use Cases: `context.Context` estándar (de `c.UserContext()`)
6. ✅ Errores de dominio mapeados a HTTP en handlers

## Ejemplo
```go
// Handler (solo aquí fiber.Ctx)
func (h *Handler) Execute(c fiber.Ctx) error {
    cmd := toDomainCommand(c)           // DTO → Domain
    result, err := h.uc.Execute(c.UserContext(), cmd)
    if err != nil { return mapError(c, err) }  // Domain error → HTTP
    return c.JSON(toResponse(result))   // Domain → DTO
}
```

## Consecuencias
- Domain 100% testeable sin servidor HTTP
- Cambio de framework HTTP no afecta lógica de negocio
- Mapeo explícito = contratos claros