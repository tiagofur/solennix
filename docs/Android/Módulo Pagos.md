---
verified: 2026-04-27
---

#android #dominio #pagos

# Módulo Pagos

> [!abstract] Resumen
> Registro de pagos vinculados a eventos. Soporta pagos parciales (abonos) con seguimiento de saldo pendiente. Sin integración directa con pasarela de pago — el registro es manual.

---

## Campos del Pago

| Campo | Tipo | Requerido |
|-------|------|-----------|
| Evento | Selector (de lista) | Sí |
| Monto | Decimal | Sí |
| Fecha de pago | DatePicker | Sí |
| Método de pago | Text | No |
| Notas | TextArea | No |

---

## Flujo de Pagos

```mermaid
sequenceDiagram
    participant UI as EventDetailScreen
    participant VM as ViewModel
    participant REPO as PaymentRepository
    participant API as Backend

    UI->>VM: addPayment(eventId, amount, date, method)
    VM->>REPO: createPayment(payment)
    REPO->>API: POST /payments
    API-->>REPO: Payment creado
    REPO-->>VM: Actualiza Flow
    VM-->>UI: Recalcula saldo pendiente
```

### Un formulario, un pago

El detalle del evento, su pantalla de pagos y el inicio usan el mismo formulario (`PaymentModal`). Su estado vive en el ViewModel (`PaymentFormState`), y cada apertura registra como máximo un pago:

| Situación | Qué pasa |
|-----------|----------|
| El pago se está enviando | El botón muestra el progreso. Otro toque no hace nada y el formulario no se puede cerrar |
| El pago se confirma | El formulario se cierra en ese momento. En "Pagar y completar" no espera a que se complete el evento |
| El pago falla | El formulario sigue abierto con sus datos y muestra el error. Reenviarlo es el mismo pago |
| El pago se registra, pero falla completar el evento | El formulario se cierra y un mensaje pide completar el evento a mano |

---

## Cálculos Financieros

| Métrica | Fórmula |
|---------|---------|
| Total del evento | Σ(productos × precio) + Σ(extras) |
| Total pagado | Σ(pagos del evento) |
| Saldo pendiente | Total del evento - Total pagado |
| Depósito requerido | Total del evento × depositPercent% |

---

## Diferencia con Web

> [!warning] Sin Stripe
> A diferencia de la Web que tiene integración con Stripe, Android registra pagos de forma **manual**. No hay procesamiento de tarjetas ni links de pago. Los pagos se registran como constancia de lo cobrado en efectivo, transferencia, etc.

---

## Archivos Clave

| Archivo | Ubicación |
|---------|-----------|
| `PaymentRepository.kt` | `core/data/repository/` |
| `PaymentModal.kt`, `PaymentFormState.kt` | `core/designsystem/component/` |

> [!info] Sin pantalla dedicada
> Los pagos se gestionan desde el detalle del evento, no tienen pantalla de lista propia en Android.

---

## Relaciones

- [[Módulo Eventos]] — pagos vinculados a eventos
- [[Módulo Dashboard]] — KPIs financieros (ingresos, pendiente)
- [[Sistema de PDFs]] — reporte de pagos en PDF
- [[Sistema de Tipos]] — modelo `Payment`
