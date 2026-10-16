# ADR 0001: Monolito Modular

## Contexto
El proyecto requiere una arquitectura que permita separación de responsabilidades, testabilidad y evolución futura sin la complejidad operacional de microservicios.

## Decisión
Implementar un **monolito modular** con las siguientes capas:

1. **Domain** - Entidades, value objects, reglas de negocio puras (sin dependencias externas)
2. **Application** - Casos de uso, orquestación (depende solo de Domain)
3. **Ports** - Interfaces que la aplicación necesita (driven ports)
4. **Adapters** - Implementaciones concretas de puertos (driving/driven adapters)
5. **Platform** - Configuración, observabilidad, infraestructura transversal

## Consecuencias

### Positivas
- Separación clara de responsabilidades
- Domain y Application testeables sin framework HTTP ni BD
- Fácil migración a microservicios si fuera necesario
- Deploy simple (un solo binario)
- Transacciones ACID sencillas

### Negativas
- Acoplamiento de despliegue (todo en un proceso)
- Escalamiento horizontal limitado a nivel de aplicación completa
- Requiere disciplina para mantener límites de capas

## Implementación
- `internal/domain/` - Cero imports de `fiber`, `pgx`, `slog`
- `internal/application/` - Solo importa `domain` y `ports`
- `internal/adapters/` - Implementa `ports` usando librerías concretas
- Reglas de importación enforceadas por estructura de paquetes