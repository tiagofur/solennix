# Sesión Activa — Solennix Agent Progress

## Estado actual

### Limpieza de warnings Xcode — 0 warnings en build limpio (branch `chore/ios-zero-build-warnings`)

Los 3 warnings de Xcode mapeados y eliminados (build limpio completo: 0 warnings en 10 targets):

| Warning | Causa | Fix |
| --- | --- | --- |
| `IsolatedConformances` DashboardViewModel.swift:223 | `@Sendable loadOrEmpty<T: Decodable>` cruza `T` hacia el actor `APIClient.getAll` | constraint `T: Decodable & Sendable` |
| `IsolatedConformances` AuthManager.swift:579 (de #1305) | `updateProfile(data: some Encodable)` → `APIClient.put` (actor) | `some Encodable & Sendable` en `put` y `updateProfile` |
| `appintentsmetadataprocessor` "extraction skipped" | La fase corre para todos los targets; los instalables sin AppIntents linkeado advierten | `AppIntents.framework` como dependencia del notification extension (system framework, costo cero) |

- Nota: `GENERATE_APP_INTENTS_METADATA` NO gatea esa fase (verificado empíricamente — corrió igual con NO); no agregar config muerta.
- Validación: build limpio 0 warnings; DashboardViewModelTests 6/6; suite 18 tests del área 0 fallos; KeychainHelperTests fallan IGUAL en main limpio (ambiental del simulador, preexistente); RevenueCat del package local pineaba 5.67.2 (incompatible toolchain) → actualizado local a 5.99.0 (Package.resolved no trackeado).

### Release train iOS 1.5.1 (build 10) — MERGEADO (#1328)

- Bump `ios/project.yml` → `MARKETING_VERSION 1.5.1` + `CURRENT_PROJECT_VERSION 10` (app, widget, notification extension) + `xcodegen generate` (pbxproj/xcschemes regenerados).
- Notas App Store (es/en, corta/larga) en `docs/release-notes/next.md`; CHANGELOG "Versiones actuales" actualizado.
- Contexto: ASC ya muestra 1.5.0 (entrada creada manualmente / Xcode Cloud; el repo nunca tuvo 1.5.0 en git — verificado con `-S`). `xcodecloud/manifest.json` quedó sin trackear (setup de Xcode Cloud local).
- Android se queda en 1.4.0 (10): los cambios del tren son iOS-only.

### Fix desfase de fecha (1 día hacia menos) en lista de eventos iOS

Reporte de usuario: en la lista de eventos la fecha sale un día antes. Diagnóstico punta a punta:

| Capa | Estado | Detalle |
| --- | --- | --- |
| Backend | ✅ OK | `event_date` DATE; entra/sale string `YYYY-MM-DD` (`to_char`), sin timezone en el camino (`crud_handler.go`, `event_repo.go`) |
| iOS detalle | ✅ OK | `fromServerDay` (UTC) + `formattedServerDay` (UTC) en `EventDetailView.swift:462` |
| iOS lista | ❌→✅ | `EventListView.apiDateFormatter` parsea a medianoche **UTC**, pero `formattedDisplayDate`/`formattedShortDate` no fijaban timezone → zona local (UTC-6 MX) → mostraba el día anterior. Fix: ambos formatters fijados a UTC + `static` internal. |

- Test regresión nuevo: `SolennixFeaturesTests/Events/EventListViewDateDisplayTests.swift` (3 tests en verde; 8 snapshot failures de EventListView son preexistentes en main, verificado con stash).
- Nota tests iOS locales: `swift test` no sirve (ActivityKit); correr con `DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer xcodebuild -scheme SolennixFeatures -destination "platform=iOS Simulator,name=iPhone 17"` desde `ios/Packages/SolennixFeatures`.

### Ops prod: compra App Store RJ COMPANY + suscripciones RC (2026-10-26/27)

- Compra identificada: `rubensjoelpinilla@gmail.com` (RJ COMPANY) — mensual `solennix_premium_monthly`, COP 29.900, 22/10, atribuida a su UUID vía alias RC.
- DB prod: `plan=pro`, `plan_expires_at=2026-11-22` (red de seguridad pedida por usuario; sweep saltea subs activas), fila `subscriptions` apple activa 22/10→22/11 06:17 UTC (fechas exactas de la API RC).
- RC: Secret API key V1 `solennix-backend-prod` creada y cableada (`REVENUECAT_API_KEY` en `.env` VPS, verificada con curl); webhook con Authorization header (estaba vacío) + `REVENUECAT_WEBHOOK_SECRET` rotado; Send test → 200 en backend; webhook muerto `Eventos Ap` (api-eventos.creapolis.dev) eliminado — era la causa de que la compra original nunca llegó (4 entregas fallidas).
- Próximo hito: renovación real 22/11 06:17 UTC (primer webhook real).

### Fix emails de reseñas (2026-10-27, commit `2b27c3a8` en `fix/review-emails-date-scan`)

- `event_review_repo.go`: `e.event_date::text` (pgx binario no escanea DATE→string); job cada 6h fallaba y ningún email de reseña salía.
- Test integración RED→GREEN (`TestListPendingEmailCandidates`, testcontainers + colima: `DOCKER_HOST=$(docker context inspect colima ...)` + `TESTCONTAINERS_RYUK_DISABLED=true`). Suite repository completa OK.

### Fix iOS: login RC tras sign-in (2026-10-27, mergeado como #1305)

- `AuthManager.onSessionStart` hook (signIn/Apple/Google/team invite) → app lo conecta a `SubscriptionManager.login` + flush mutaciones (causa raíz de compras anónimas `$RCAnonymousID`).
- `SubscriptionManager.login` ya no traga errores: log con os.Logger.

### Trabajo previo sin commitear (sesiones anteriores)

- `odd/tasks/*` modificados + 4 tests web nuevos sin commit (P1 web leaks/races).

## Siguiente tarea
- Mergear PR del tren 1.5.1, archivar desde Xcode con 1.5.1 (10) y adjuntar a la versión 1.5.1 en ASC.
- Decidir si se commitea `xcodecloud/manifest.json` (setup Xcode Cloud).
- Renovación RC 22/11: verificar primer webhook real.
