---
verified: 2026-12-31
---

#android #widgets #servicios #glance

# Widgets y Servicios

> [!abstract] Resumen
> Widgets de home screen con **Glance AppWidget** para acceso rápido: próximos eventos, KPIs, y acciones rápidas. Quick Settings tile para crear eventos. Firebase Messaging para push notifications.

---

## Home Screen Widgets

### Upcoming Events Widget

| Aspecto | Detalle |
|---------|---------|
| Framework | Glance AppWidget |
| Contenido | Lista de próximos 3-5 eventos con fecha y tipo |
| Tap | Deep link a `solennix://event/{id}` |
| Refresh | Cada sync de WorkManager (15 min) |

### KPI Widget

| Aspecto | Detalle |
|---------|---------|
| Contenido | Cards compactas con métricas clave |
| Métricas | Ingresos del mes, eventos pendientes |
| Tap | Deep link a Dashboard |

### Quick Actions Widget

| Aspecto | Detalle |
|---------|---------|
| Contenido | Botones de acceso rápido |
| Acciones | Nuevo evento, nuevo cliente, búsqueda |
| Tap | Deep links respectivos |

---

## Quick Settings Tile

| Aspecto | Detalle |
|---------|---------|
| Tipo | `TileService` |
| Acción | Crear nuevo evento |
| Deep link | `solennix://new-event` |

---

## Firebase Messaging

`PushDeviceRegistrar` (`core/data/push/`) observa la sesión y mantiene el teléfono registrado solo para la cuenta abierta.

| Momento | Qué hace |
|---------|----------|
| Inicia una sesión (correo, Google, Apple, invitación, sesión restaurada o biometría) | `POST /devices/register` con `token` y `platform: "android"` |
| Firebase cambia el token | Registra el token nuevo si hay una sesión abierta |
| Cerrar sesión | `POST /devices/unregister` antes de cerrar la sesión en el servidor; espera 2 segundos como máximo, y otros 3 por el cierre en el servidor |
| Sesión vencida o cierre sin conexión | Descarta el token de Firebase, para que lo enviado a la cuenta anterior ya no llegue. Si falla, lo reintenta al volver a abrir la app |
| La app vuelve al frente sin estar registrada | Reintenta el registro |
| Entra otra cuenta sin haber cerrado la anterior | Descarta el token y registra uno nuevo |

**Permiso (Android 13+):** se pide una sola vez, cuando un organizador llega al inicio y el servidor ya aceptó el registro. El registro no depende de la respuesta.

![Permiso de notificaciones sobre el inicio](assets/permiso-notificaciones.jpg)

**Envío:** el backend necesita `FCM_CREDENTIALS_JSON`; sin esa variable, el teléfono queda registrado pero no se envía nada.

---

## Notificaciones Locales

| Tipo | Trigger | Contenido |
|------|---------|-----------|
| Evento del día | SyncWorker detecta evento hoy | "Tenés un evento hoy: {nombre}" |

---

## Archivos Clave

| Archivo | Ubicación |
|---------|-----------|
| `UpcomingEventsWidget.kt` | `widget/` |
| `KPIWidget.kt` | `widget/` |
| `QuickActionsWidget.kt` | `widget/` |
| `NewEventTileService.kt` | `app/service/` |
| `SolennixMessagingService.kt` | `app/service/` |
| `PushDeviceRegistrar.kt` | `core/data/push/` |
| `NotificationPermissionRequest.kt` | `app/push/` |

---

## Relaciones

- [[Navegación]] — deep links desde widgets
- [[Sincronización Offline]] — refresh de datos para widgets
- [[Módulo Dashboard]] — KPIs compartidos
- [[Módulo Eventos]] — datos de eventos en widgets
