# ADR 0004: Tabla de decisión del motor de diagnóstico

## Contexto
El motor de diagnóstico debe ser **determinista, explicable y auditable**. Reglas implícitas o "magic logic" no son aceptables en sistemas financieros.

## Decisión
Implementar el diagnóstico como **tabla de decisión explícita** con prioridades documentadas y función pura.

### Prioridades (orden de evaluación)

| Prioridad | Condición | Diagnóstico |
|-----------|-----------|-------------|
| 1 | ∃ fuente `CONFIRMED` + correlación `RELIABLE` | `CONFIRMED` |
| 2 | ∃ fuente `REJECTED` + correlación `RELIABLE` + ¬`CONFIRMED` | `INCONSISTENT` |
| 3 | ∃ fuente `PENDING` + ¬`CONFIRMED` + ¬`REJECTED` confiable | `PENDING` |
| 4 | Todas fuentes `NOT_FOUND` (correlación confiable o sin refs) | `NOT_FOUND` |
| 5 | Estados financieros contradictorios + correlación confiable | `INCONSISTENT` |
| 6 | ≥1 error técnico + resto inconcluso | `PARTIAL` |
| 7 | Combinación ambigua sin evidencia decisiva | `INCONCLUSIVE` |
| 8 | Sin fuentes / todas fallaron técnicamente | `INCONCLUSIVE` |

### Correlación (pre-requisito para diagnóstico)

| Resultado | Significado | Uso en diagnóstico |
|-----------|-------------|-------------------|
| `RELIABLE` | Match por ID fuerte (`end_to_end_id`, `tracking_id`) | Confirma misma operación |
| `AMBIGUOUS` | Match por importe+fecha+ref parcial, sin ID fuerte | No confirma, flag revisión |
| `NOT_FOUND` | Fuente no tiene registro | Contribuye a `NOT_FOUND` |
| `CONFLICTING_REFS` | Mismo ID correlación, refs/importe difieren | Flag `INCONSISTENT` |
| `AMOUNT_MISMATCH` | Mismo ID correlación, importe distinto | Flag `INCONSISTENT` |
| `CURRENCY_MISMATCH` | Mismo ID correlación, moneda distinta | Flag `INCONSISTENT` |

### Implementación
- `DiagnosisEngine.Diagnose(results, correlations) → Diagnosis` **función pura**
- `CorrelationEngine.Correlate(internal, external) → Correlation` **función pura**
- Sin estado, sin side effects, 100% testeable
- `rules_version` en cada investigación para trazabilidad

## Test Cases obligatorios (verificación)

| TC | Fuentes | Correlación | Diagnóstico esperado |
|----|---------|-------------|---------------------|
| TC-01 | Int:CONF, A:CONF, B:CONF | Todas RELIABLE | CONFIRMED |
| TC-02 | Int:CONF, A:NOT_FOUND, B:timeout | Int-A RELIABLE | CONFIRMED |
| TC-03 | Int:PEND, A:PEND, B:PEND | Todas RELIABLE | PENDING |
| TC-04 | Int:CONF, A:REJ, B:CONF | Int-A RELIABLE | INCONSISTENT |
| TC-05 | Int:NOT_FOUND, A:NOT_FOUND, B:NOT_FOUND | Todas RELIABLE | NOT_FOUND |
| TC-06 | Int:CONF, A:timeout, B:CONF | Int-B RELIABLE | CONFIRMED |
| TC-07 | Int:PEND, A:timeout, B:INDET | - | PARTIAL |
| TC-08 | Int:NOT_FOUND, A:AMBIGUOUS, B:NOT_FOUND | AMBIGUOUS | INCONCLUSIVE |

## Consecuencias
- ✅ Determinismo garantizado
- ✅ Explicabilidad: cada diagnóstico tiene evidencia trazable
- ✅ Testabilidad: tabla = casos de prueba
- ✅ Evolución: agregar reglas = nueva prioridad documentada
- ✅ Auditoría: `rules_version` + evidencias persistidas