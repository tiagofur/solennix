---
verified: 2026-04-27
---

#ios #cache #offline #swiftdata

# Caché y Offline

> [!abstract] Resumen
> **SwiftData** como caché local para datos offline. Modelos `@Model` separados de los modelos de dominio (`Cached*`). `NetworkMonitor` detecta conectividad y muestra banner offline. `CacheManager` coordina el acceso.

---

## Configuración

| Aspecto | Valor |
|---------|-------|
| Framework | SwiftData (iOS 17+) |
| ModelContainer | `SolennixModelContainer.create()` |
| Fallback | In-memory si falla persistencia en disco |
| App Group | `group.com.solennix.app` (compartido con widgets) |

---

## Modelos Cacheados

| Modelo SwiftData | Modelo de dominio | Campos |
|-----------------|------------------|--------|
| `CachedClient` | `Client` | id, name, phone, email, address, city |
| `CachedEvent` | `Event` | id, clientId, eventDate, serviceType, status, totalAmount |
| `CachedProduct` | `Product` | id, name, category, basePrice, isActive |

> [!tip] Modelos @Model
> Los modelos de SwiftData usan `@Model` macro y son independientes de los modelos `Codable` de dominio. El `CacheManager` maneja la conversión.

---

## Flujo Offline

```mermaid
graph TD
    NM["NetworkMonitor"] -->|"detecta estado"| ONLINE{¿Online?}
    ONLINE -->|Sí| API["Fetch de API"]
    ONLINE -->|No| CACHE["Leer de SwiftData"]
    API -->|"response"| UPDATE["Actualizar caché"]
    UPDATE --> UI["Mostrar datos"]
    CACHE --> UI
    ONLINE -->|No| BANNER["Mostrar banner offline"]

    style NM fill:#C4A265,color:#000
    style API fill:#007AFF,color:#fff
    style CACHE fill:#2D6A4F,color:#fff
    style BANNER fill:#FF3B30,color:#fff
```

---

## Cola de Cambios sin Conexión

`OfflineMutationQueue` guarda en `UserDefaults` los `POST`, `PUT` y `DELETE` que fallan por falta de red. `APIClient.flushQueuedMutations()` los envía en orden al abrir la app, al iniciar sesión y al volver la conexión.

- **Cada cambio pertenece a una cuenta.** Se guarda el `user_id` del token con el que se intentó enviar, y solo sale con un token de esa misma cuenta. Si la sesión se cerró a mitad de un guardado, el cambio queda a nombre de la última cuenta que tuvo sesión.
- **Al cerrar sesión** se intenta enviar lo pendiente durante un máximo de 3 s. Lo que no sale, o lo que queda al vencer la sesión, espera en el teléfono hasta que esa cuenta vuelva a entrar. Otra cuenta no lo ve ni lo envía.
- **Cambios de versiones anteriores**, sin cuenta guardada: pasan a la primera cuenta que envía la cola.
- **No se ponen en cola** la eliminación de la cuenta ni la baja del teléfono para avisos. Eliminar la cuenta descarta sus cambios pendientes.

---

## NetworkMonitor

```swift
@Observable
public final class NetworkMonitor {
    var isConnected: Bool = true

    init() {
        let monitor = NWPathMonitor()
        monitor.pathUpdateHandler = { path in
            self.isConnected = path.status == .satisfied
        }
        monitor.start(queue: .global())
    }
}
```

> [!important] Banner Offline
> Cuando `isConnected == false`, ContentView muestra un banner prominente en la parte superior indicando que se están mostrando datos del caché.

---

## Widget Data Sharing

| Aspecto | Detalle |
|---------|---------|
| Mecanismo | App Group container compartido |
| App Group | `group.com.solennix.app` |
| Datos compartidos | Próximos eventos, KPIs |
| Actualización | Desde la app principal al cargar datos |

---

## Oportunidades de Mejora

> [!warning] Gaps conocidos
> - **Sin sync en background**: no hay equivalente a WorkManager de Android
> - **Rechazos definitivos**: un cambio en cola que el servidor rechaza (4xx) se descarta con un aviso
> - **Sin conflict resolution**: no hay lógica para resolver ediciones concurrentes
> - **Sin refresh automático de caché**: datos cacheados pueden volverse stale
> - **Caché parcial**: solo Client, Event, Product — faltan Inventory, Payment

---

## Archivos Clave

| Archivo | Ubicación |
|---------|-----------|
| `CachedClient.swift` | `SolennixCore/Cache/` |
| `CachedEvent.swift` | `SolennixCore/Cache/` |
| `CachedProduct.swift` | `SolennixCore/Cache/` |
| `SolennixModelContainer.swift` | `SolennixCore/Cache/` |
| `NetworkMonitor.swift` | `SolennixNetwork/` |
| `OfflineMutationQueue.swift` | `SolennixNetwork/` |

---

## Relaciones

- [[Arquitectura General]] — SwiftData en la capa de datos
- [[Sistema de Tipos]] — modelos de dominio vs @Model de caché
- [[Manejo de Estado]] — CacheManager como manager global
- [[Widgets y Live Activities]] — App Group para datos compartidos
