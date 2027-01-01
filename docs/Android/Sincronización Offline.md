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
| Se perdió la respuesta al crear un evento | Antes de crearlo otra vez se busca en el servidor uno igual al que se intentó crear (`events.sent_as`). El cliente HTTP no repite por su cuenta esa petición |
| Se elimina un evento que no se ha enviado | Solo se quita del teléfono. Si su creación sí llegó, reaparece con la siguiente descarga y se puede eliminar |
| Se edita mientras se envía | La edición nueva queda en la cola |

Las líneas, el equipo, los insumos y el personal de un evento no se encolan: el formulario avisa que no se guardaron.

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
| `SyncWorker.kt` | `app/worker/` |
| `SyncWorkManagerInitializer.kt` | `app/` |

---

## Relaciones

- [[Base de Datos Local]] — Room como destino del sync
- [[Capa de Red]] — Ktor como fuente de datos remotos
- [[Inyección de Dependencias]] — HiltWorker para DI en WorkManager
- [[Módulo Dashboard]] — consume datos sincronizados para KPIs
