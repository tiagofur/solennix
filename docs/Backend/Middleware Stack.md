---
verified: 2026-04-27
---

# Middleware Stack

#backend #middleware #arquitectura

> [!abstract] Resumen
> Cadena de middleware composable que se ejecuta en orden intencencional. Cada middleware tiene una responsabilidad específica.

 Recovery captura panics → CORS configura or origines → Security Headers OWASP → Logger estructurado → Auth valida JWT → Rate Limit protege → AdminOnly verifica roles.

---

## Diagrama de Flujo

```mermaid
graph LR
    Request["HTTP Request"]
    Recovery --> CORS
    CORS --> Security
    Security --> Logger
    Logger --> Auth["Auth Middleware"]
    Auth --> RateLimit
    RateLimit --> AdminOnly
    AdminOnly --> Handler

    style Request fill:#1B2A4A,color:#fff,stroke:#C4A265
    style Recovery fill:#C4A265,color:#1B2A4A,stroke:#C4A265
    style CORS fill:#2D6A4F,color:#fff,stroke:#C4A265
    style Security fill:#8B2A4A,color:#fff,stroke:#C4A265
    style Logger fill:#F5F0E8,stroke:#C4A265,color:#1A1A1A
    style Auth fill:#2D6A4F,color:#C4A265,stroke:#C4A265
    style RateLimit fill:#E8B2A4A,stroke:#C4A265,color:#fff
    style AdminOnly fill:#C4A265,color:#fff,stroke:#C4A265
    style Handler fill:#1B2A4A,color:#F5F0E8
```

## Middleware por Capa

| Middleware | Archivo | Responsabilidad |
|-----------|---------|---------------|
| **Recovery** | `middleware/recovery.go` | Captura panics, stack trace → 500 |
| **CORS** | `middleware/cors.go` | Orígenes configurables, credentials, preflight cache |
| **Security Headers** | `middleware/security.go` | X-Frame-Options, CSP, HSTS, X-Content-Type-Options, Referrer-Policy, Permissions-Policy |
| **Logger** | `middleware/logging.go` | method, path, status, duration, remote IP con slog |
| **Auth** | `middleware/auth.go` | JWT validation (cookie/header), blacklist check, context injection |
| **RateLimit** | `middleware/ratelimit.go` | Fixed window counter por IP, cleanup automático |
| **AdminOnly** | `middleware/admin.go` | Verifica role `admin` en DB |
| **Idempotency** | `middleware/idempotency.go` | Responde las creaciones repetidas con el resultado original (`X-Idempotency-Key`) |

> [!important] Orden
El orden de los middleware es **intencional**. Recovery DEBE ser el primero para capturar panics en cualquier middleware posterior.

 Auth debe ejecutarse ANTES de RateLimit para que los rate limits se apliquen solo a usuarios autenticados.

## Detalle de Auth Middleware

```mermaid
graph TD
    A[Cookie: auth_token] --> B{¿Presente?}
    B -->|Sí| C[Usa token]
    B -->|No| D[Header: Authorization]
    D --> E{¿Bearer presente?}
    E -->|Sí| C[Extraer token]
    E -->|No| F[401: Auth required]

    C --> G[SHA-256 blacklist check]
    G --> H{ValidateToken JWT]
    H -->|Válido| I[Inyectar UserID + Email en context]
    H -->|Inválido| J[401]

    style A fill:#C4A265,color:#1B2A4A
    style B fill:#2D6A4F,color:#1B2A4A
    style C fill:#E74C3C,color:#1B2A4A
    style D fill:#E74C3C,color:#1B2A4A
    style E fill:#E74C3C,color:#1B2A4A
    style F fill:#C4A265,color:#1A1A1A
    style G fill:#C4A265,color:#1A1A1A
    style H fill:#C4A265,color:#1A1A1A
    style I fill:#C4A265,color:#F5F0E8
```

> [!warning] Token Blacklist
> El `AccessTokenBlacklist` usa un `sync.Map` con hashes SHA-256. Esto es un **mecanismo en memoria** — no persiste entre reinicios. Para logout definitivo, se necesitaría una solución más robusta (Redis, DB table, o JWT con `jti` claim).

## Rate Limiting

| Ruta | Limite | Ventana |
|------|-------|---------|
| `/api/auth/*` | 5 req/min | 1 minuto |
| `/api/uploads/image` | 5 req/min | 1 minuto |
| `/api/search` | 30 req/min | 1 minuto |
| `/api/admin/*` | 30 req/min | 1 minuto |
| Rutas autenticadas, por usuario (Basic y Pro) | 300 req/min | 1 minuto |
| Rutas autenticadas, por usuario (Business y Premium) | 500 req/min | 1 minuto |

> [!note] El límite por usuario es anti-abuso
> No es un límite comercial del plan. Se configura con `USER_RATE_LIMIT_*` y, al superarse, responde `429` con `Retry-After` y un mensaje traducido que no menciona el plan.

> [!note] Algoritmo: Fixed Window Counter
> Simple pero funcional. No so sofisticado como sliding window o token bucket, pero suficiente para el caso de uso actual. Futuro: migrar a Redis con sliding window.

## Creaciones repetidas (`X-Idempotency-Key`)

Si el servidor guarda un registro pero la respuesta se pierde, la app lo vuelve a enviar. Con esta cabecera, el reenvío recibe la respuesta original y no crea nada.

**Endpoints cubiertos** (solo `POST`): `/clients`, `/events`, `/products`, `/inventory`, `/payments`, `/unavailable-dates`, `/staff` y `/staff/teams`. Los demás ignoran la cabecera, incluidas las fotos de eventos, el perfil público y los enlaces de solicitudes.

| Caso | Respuesta |
|------|-----------|
| Misma cuenta, clave y datos | `201` con el cuerpo original y `Idempotency-Replayed: true`, aunque el registro haya cambiado o se haya borrado |
| Varias copias a la vez | Se crea un registro y todas reciben la misma respuesta |
| El primer intento falló | La clave queda libre: se puede reintentar, también con los datos corregidos |
| Misma clave con otros datos u otro endpoint | `422`, no crea nada |
| Misma clave en otra cuenta | Son independientes |
| Clave de más de 255 caracteres, con espacios o no ASCII | `400` |
| No se puede consultar la clave | `503`, se puede reintentar |
| Sin clave | Cada solicitud crea un registro |

**Cómo funciona:** la clave y la respuesta se guardan en `idempotency_keys` en la misma transacción que el registro (`repository.SaveIdempotentResultTx`), así que nunca queda una sin la otra. La clave primaria `(user_id, key)` hace que una copia simultánea espere a la primera y se deshaga. Un reenvío no genera notificaciones ni actividad.

**Conservación:** 30 días (`repository.IdempotencyKeyRetention`). Una tarea cada hora borra las más antiguas. La respuesta guardada incluye los datos del registro, también si se borra antes de ese plazo. Después del plazo, un reenvío crea el registro otra vez.

**Para cubrir otro endpoint:** debe crear un solo registro y responder `201` con él. Guardar el resultado en la transacción de la creación y añadir el middleware `once` a la ruta en `router.go`.

### Qué debe enviar un cliente

1. Una clave aleatoria nueva (UUID) por cada registro, creada y guardada **antes** del primer envío.
2. La misma clave y los mismos datos en cada reenvío, también después de reiniciar la app. El orden de los campos JSON no importa.
3. Si el resultado de un envío no se conoce y la persona edita el registro, reenviar primero los datos originales y mandar la edición después como `PUT`. Con los datos editados, la misma clave da `422`.

iOS crea la clave antes de enviar y la repite, con los mismos datos, en los cambios en cola. Los guarda en la cola cuando el envío falla por la red, no antes: si la app se cierra a mitad del envío, el cambio no queda en cola. Android guarda la clave y los datos antes de enviar: ver [[Sincronización Offline#Creaciones sin duplicados]].

## Relaciones

- [[Arquitectura General]] — Posición del middleware en las capas
- [[Autenticación]] — Detalle del middleware Auth
- [[Seguridad]] — Headers de seguridad
