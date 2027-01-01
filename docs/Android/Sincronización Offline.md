---
verified: 2026-04-27
---

#android #sync #offline #workmanager

# Sincronización Offline

> [!abstract] Resumen
> Cada pantalla descarga sus datos a Room al abrirse y los cambios hechos sin conexión se envían solos. `SyncWorker` descarga todo e indexa App Search, pero hoy no está programado.

---

## Arquitectura de Sync

```mermaid
sequenceDiagram
    participant WM as WorkManager
    participant SW as SyncWorker
    participant REPO as Repositories
    participant API as Ktor Client
    participant DB as Room DB
    participant IDX as App Search

    WM->>SW: Ejecuta cada 15 min
    SW->>REPO: syncAll()

    loop Para cada entidad
        REPO->>API: GET /entity
        API-->>REPO: Lista actualizada
        REPO->>DB: upsert(entities)
    end

    SW->>IDX: indexForSearch()
    SW->>SW: Verifica eventos del día
    SW-->>WM: Result.success()
```

---

## Configuración del Worker

| Aspecto | Valor |
|---------|-------|
| Tipo | `PeriodicWorkRequest` |
| Intervalo | 15 minutos |
| Constraints | `NetworkType.CONNECTED` |
| Retry | `BackoffPolicy.EXPONENTIAL` |
| Inyección | `@HiltWorker` con assisted injection |

---

## Datos Sincronizados

| Entidad | Dirección | Detalle |
|---------|-----------|---------|
| Events | Server → Local | Lista completa + upcoming |
| Clients | Server → Local | Lista completa |
| Products | Server → Local | Lista completa |
| Inventory | Server → Local | Lista completa |
| Payments | Server → Local | Lista completa |

> [!warning] `SyncWorker` no está programado
> Nadie llama a `schedulePeriodicSync()`: hoy cada pantalla descarga sus datos al abrirse. Los cambios sin enviar no dependen del worker.

---

## Cambios sin enviar

Sin conexión se pueden crear, editar y eliminar eventos, y eliminar clientes y personal. La fila queda en Room con `PENDING_INSERT`, `PENDING_UPDATE` o `PENDING_DELETE` y una descarga no la reemplaza. Solo se encola por falta de conexión: cualquier otro error llega a la pantalla.

`UnsentChangesUploader` los envía al abrir una sesión, cuando la app vuelve al primer plano y antes de cerrar sesión. Lo que el servidor rechaza sigue en la cola y no frena lo demás.

| Caso | Qué pasa |
|------|----------|
| La cuenta se va del teléfono | `UnsentChangesStore` pasa sus cambios a la tabla `unsent_changes`, con el id de la cuenta. Ninguna pantalla lee esa tabla |
| La cuenta vuelve a entrar | Sus cambios regresan a las tablas normales y se envían |
| Se perdió la respuesta al crear un evento | Se envía otra vez con la misma clave y los mismos datos, y el servidor no lo duplica. Ver [[#Creaciones sin duplicados]] |
| El servidor falla (5xx) al crear un evento | La pantalla muestra el error y el evento queda en la cola con su clave. Si al guardar otra vez el servidor rechaza los datos, se quita |
| Se elimina un evento que no se ha enviado | Solo se quita del teléfono. Si su creación sí llegó, reaparece con la siguiente descarga y se puede eliminar |
| Se edita mientras se envía | La edición nueva queda en la cola |

Las líneas, el equipo, los insumos y el personal de un evento no se encolan: el formulario avisa que no se guardaron.

---

## Creaciones sin duplicados

Cada registro nuevo lleva una clave aleatoria en `X-Idempotency-Key`. La clave y el JSON exacto se guardan en Room **antes** del primer envío, también con conexión, y se repiten en cada reenvío. Las reglas del servidor están en [[Middleware Stack#Creaciones repetidas (`X-Idempotency-Key`)|Middleware Stack]].

| | Eventos | Clientes, productos, inventario, pagos, fechas bloqueadas, personal y equipos |
|---|---|---|
| Dónde se guarda | `events.sent_as`, `idempotency_key` e `idempotency_key_at` (y en `unsent_changes` si la cuenta se va) | `creation_attempts`, hasta conocer el resultado |
| Quién reenvía | `UnsentChangesUploader`, también tras reiniciar la app | La persona, al guardar otra vez. No se crean sin conexión |
| Código | `EventRepository` | `RecordCreator` |

| Caso | Qué pasa |
|------|----------|
| Se edita después de un envío de resultado desconocido | Se reenvían los datos originales con su clave y luego la edición como `PUT`. Si el servidor rechaza los originales, no creó nada: se crea con los datos editados |
| `201` con `Idempotency-Replayed: true` | Éxito. Se lee el registro actual, porque esa respuesta puede ser antigua. Si ya se borró, se crea de nuevo con otra clave y los datos actuales. Un `404` del detalle no basta para saberlo, porque el backend también lo devuelve si falla su base de datos: se confirma con el listado |
| `5xx`, `401`, `403` o `429` en un reenvío | No dice nada del intento anterior: se conserva la clave |
| Se cierra sesión | Los eventos se apartan con su clave; `creation_attempts` se vacía |

**Qué cuenta como el mismo registro:** los formularios de pantalla completa usan un id por formulario. También los pagos, cuyo formulario sigue abierto si falla (ver [[Módulo Pagos]]). El cliente rápido y las fechas bloqueadas se guardan desde diálogos que se cierran antes de la respuesta, así que solo cuenta como reintento uno con datos idénticos. Lo mismo pasa con un pago si se cierra su formulario y se abre otro: con otro importe es otro pago, porque sobrescribir el anterior podría borrar un pago real.

> [!warning] Límite conocido
> Si se pierde la respuesta de un pago, la persona cierra el formulario, lo ve en la lista y no reintenta, un segundo pago real con los mismos evento, importe, fecha, método y notas se toma por el reintento del primero. Solo pasa una vez y durante 30 días como máximo. Basta con escribir una nota distinta.

### Comparación por contenido

`looksLike` (`UnkeyedCreationMatch.kt`) busca en el servidor un evento igual al enviado. Puede confundir dos eventos iguales, así que solo se usa cuando la clave no basta:

- Eventos que una versión anterior dejó en la cola. Se buscan una vez y, si no aparecen, reciben una clave.
- Claves de más de 30 días, que el servidor ya pudo olvidar.

La primera parte se puede quitar cuando nadie actualice desde la 1.6.2 o anterior.

> [!warning] Publicar primero el backend
> Un servidor sin soporte ignora la clave. La app funciona igual, pero un evento cuya respuesta se pierde se duplicaría. Por eso el cliente HTTP sigue sin repetir por su cuenta la creación de eventos.

---

## Notificaciones de Eventos

Después de cada sync, el worker verifica si hay eventos programados para hoy y genera notificaciones:

```kotlin
// En SyncWorker
private fun checkTodayEvents(events: List<Event>) {
    val today = LocalDate.now()
    val todayEvents = events.filter {
        LocalDate.parse(it.eventDate) == today
    }
    todayEvents.forEach { event ->
        notificationManager.showEventReminder(event)
    }
}
```

---

## App Search Indexing

Post-sync, los datos se indexan para búsqueda rápida en el dispositivo:

| Tipo indexado | Campos | Deep link |
|--------------|--------|-----------|
| Eventos | nombre, tipo, fecha | `solennix://event/{id}` |
| Clientes | nombre, teléfono, email | `solennix://client/{id}` |
| Productos | nombre, categoría | `solennix://product/{id}` |

---

## Oportunidades de Mejora

> [!warning] Gaps conocidos
> - **Sin resolución de conflictos**: si el user edita offline y otro dispositivo también, gana el último sync
> - **Sin indicador de estado offline**: la UI no muestra si los datos son del caché o frescos
> - **Sin optimistic updates**: las acciones esperan la respuesta del server
> - **Intervalo fijo**: 15 minutos puede ser demasiado frecuente para batería

---

## Archivos Clave

| Archivo | Ubicación |
|---------|-----------|
| `UnsentChangesUploader.kt`, `UnsentChangesStore.kt` | `core/data/unsent/` |
| `RecordCreator.kt`, `IdempotencyKey.kt` | `core/data/creation/` |
| `SyncWorker.kt` | `app/worker/` |
| `SyncWorkManagerInitializer.kt` | `app/` |

---

## Relaciones

- [[Base de Datos Local]] — Room como destino del sync
- [[Capa de Red]] — Ktor como fuente de datos remotos
- [[Inyección de Dependencias]] — HiltWorker para DI en WorkManager
- [[Módulo Dashboard]] — consume datos sincronizados para KPIs
