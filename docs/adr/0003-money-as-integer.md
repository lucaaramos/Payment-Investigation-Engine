# ADR 0003: Money como entero (unidades menores)

## Contexto
Representar importes monetarios con precisión exacta es crítico en sistemas financieros. `float64` introduce errores de redondeo inaceptables.

## Decisión
Usar **`int64` representando unidades menores** (centavos, cents, etc.) para todos los importes monetarios.

### Implementación
```go
type Money int64  // Siempre en unidad menor

// 1500.00 ARS → Money(150000)
// 25.50 USD   → Money(2550)
// 100 JPY     → Money(100)  (JPY no tiene decimales)
```

### Operaciones
- Suma/resta: nativas (`m1 + m2`)
- Multiplicación/división por enteros: nativas
- Comparación: nativa
- Formatting: `MajorUnits()` → "1500.00"
- Parsing: `ParseMoney("1500.00", CurrencyARS)` → `Money(150000)`

### Persistencia
- PostgreSQL: `BIGINT` (`amount_minor`)
- Check constraint: `amount_minor >= 0`
- No `NUMERIC`/`DECIMAL` para evitar complejidad de drivers

## Alternativas consideradas

| Opción | Pros | Contras |
|--------|------|---------|
| `float64` | Simple, nativo | **Precision loss** inaceptable |
| `shopspring/decimal` | Precisión arbitraria | Dependencia externa, overhead |
| `int64` minor units | **Nativo, zero-deps, exacto** | Requiere convención de unidad menor |

## Consecuencias
- ✅ Precisión exacta garantizada
- ✅ Zero dependencies
- ✅ Performance nativo
- ✅ Comparación y ordenamiento naturales
- ⚠️ Requiere disciplina: siempre unidad menor
- ⚠️ Parsing/formatting explícito en boundaries