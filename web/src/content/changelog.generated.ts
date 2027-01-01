// AUTO-GENERATED FILE. DO NOT EDIT DIRECTLY.
// Source: versioning/releases.json
export const changelogData = {
  "schemaVersion": 1,
  "updatedAt": "2026-12-30",
  "currentVersions": {
    "web": {
      "version": "1.0.1",
      "source": "web/package.json"
    },
    "ios": {
      "version": "1.6.2",
      "build": "13",
      "source": "ios/project.yml"
    },
    "android": {
      "version": "1.6.2",
      "build": "15",
      "source": "android/app/build.gradle.kts"
    },
    "backend": {
      "version": "1.0.4",
      "source": "backend/VERSION"
    }
  },
  "releases": [
    {
      "id": "2026-12-30-mobile-1.6.2-faster-start",
      "date": "2026-12-30",
      "title": "Móvil 1.6.2: empezar es más rápido",
      "summary": "Release pareado iOS + Android centrado en los primeros minutos con la app: una bienvenida más corta que lleva directo a crear la cuenta. Acompaña la renovación de las fichas de App Store y Google Play.",
      "platforms": {
        "web": [],
        "ios": [
          "Bienvenida: pasa a dos pantallas, muestra los tres pasos hasta la primera cotización y ofrece crear la cuenta o iniciar sesión.",
          "Botones: el botón principal usa dorado sólido con texto azul marino, más fácil de leer.",
          "Montos: inventario, productos y costos del evento ya no muestran «MX$» en teléfonos en inglés o de otra región.",
          "Eventos: el consejo sobre la lista y el calendario explica qué hace el selector.",
          "Versionado: 1.6.2 (build 13)."
        ],
        "android": [
          "Bienvenida: pasa a dos pantallas, muestra los tres pasos hasta la primera cotización y ofrece crear la cuenta o iniciar sesión.",
          "Textos: la app habla en español de México en todas sus pantallas.",
          "Reseñas: después de crear varios eventos, Google Play puede invitarte a calificar la app.",
          "Registro: la pantalla explica qué debe llevar la contraseña y avisa si las dos no coinciden.",
          "Idioma: el catálogo de ejemplo y los avisos de la cuenta llegan en el idioma de la app, y ya no siempre en inglés.",
          "Inicio: los botones de un evento vencido con saldo pendiente se leen completos.",
          "Entrada: si falta verificar el correo, la app lo explica y permite pedir otro enlace; al cerrar sesión ya no queda escrita la contraseña.",
          "Versionado: 1.6.2 (versionCode 15)."
        ],
        "backend": []
      }
    },
    {
      "id": "2026-12-23-android-1.6.1-usage-fixes",
      "date": "2026-12-23",
      "title": "Android 1.6.1: correcciones de uso diario",
      "summary": "Release de Android centrado en correcciones tras revisar y probar la app: montos, borrados, eventos que podían duplicarse o perder datos, lista de compras, registro y accesos directos. Suma respuesta rápida en Solicitudes y la revisión de cuentas bloqueadas, a la par de iOS 1.6.1.",
      "platforms": {
        "web": [],
        "ios": [],
        "android": [
          "Solicitudes: respuesta rápida por WhatsApp o correo, aviso si la fecha choca con otro evento, tipo de evento predefinido en los enlaces y conversión a evento que pide la fecha y las personas cuando faltan.",
          "Solicitudes: la pestaña de enlaces vuelve a cargar y a crear enlaces, y los tipos de evento se muestran con su nombre.",
          "Cuenta: crear una cuenta ya no muestra un error después de haberla creado, y restablecer la contraseña vuelve a funcionar.",
          "Cuenta: si tu cuenta está bloqueada, puedes pedir la revisión desde el inicio de sesión.",
          "Eventos: la lista abre con los próximos eventos primero.",
          "Eventos: corregidos casos en que crear o editar un evento podía duplicarlo, rechazar los cambios o perder datos.",
          "Eventos: los insumos vuelven a poder editarse en el formulario, y un evento que falta en el teléfono se descarga al abrirlo.",
          "Lista de compras: incluye los ingredientes de las recetas, con lo necesario, lo que hay en stock y lo que falta comprar.",
          "Montos: las cantidades con coma, como 1,500.50, se leen bien en todos los campos, y un monto mal escrito ya no se guarda como otro número.",
          "Pagos: aviso antes de guardar un pago mayor al saldo.",
          "Moneda: cambiar el idioma o la región del teléfono ya no cambia la moneda de tu cuenta.",
          "Borrados: eliminar un evento, producto o insumo se completa aunque salgas de la pantalla, y puedes deshacerlo durante unos segundos.",
          "Productos: editar un producto ya no borra su receta ni la configuración de sus ingredientes.",
          "Cotización rápida: exportar el PDF vuelve a funcionar.",
          "Calendario: el acceso directo del icono y el botón del widget ya no cierran la app.",
          "Suscripción: las compras quedan siempre ligadas a la cuenta con la que iniciaste sesión.",
          "Versionado: 1.6.1 (versionCode 14)."
        ],
        "backend": []
      }
    },
    {
      "id": "2026-12-23-ios-1.6.1-usage-fixes",
      "date": "2026-12-23",
      "title": "iOS 1.6.1: correcciones de uso diario en iPhone y iPad",
      "summary": "Release de iOS centrado en correcciones tras probar la app completa en iPhone y iPad: datos que podían perderse al editar, montos, notificaciones y enlaces, uso sin conexión y diseño en iPad. Suma respuesta rápida en Solicitudes y la revisión de cuentas bloqueadas.",
      "platforms": {
        "web": [],
        "ios": [
          "Solicitudes: respuesta rápida por WhatsApp o correo, aviso si la fecha choca con otro evento, tipo de evento predefinido en los enlaces y conversión a evento que pide la fecha y las personas cuando faltan.",
          "Cuenta: si tu cuenta está bloqueada, puedes pedir la revisión desde el inicio de sesión.",
          "Eventos: la lista abre con los próximos eventos primero.",
          "Pagos: aviso antes de guardar un pago mayor al saldo.",
          "Moneda: cambiar el idioma o la región del iPhone ya no cambia la moneda de tu cuenta.",
          "Datos: corregidos casos en que editar eventos, productos o recetas podía perder cambios, duplicar eventos o alterar totales, precios y descuentos.",
          "Formularios: si un producto, insumo, cliente o integrante del personal no carga, la app ya no deja guardar encima y ofrece reintentar.",
          "Notificaciones y enlaces: tocar una notificación ya no cierra la app, y los enlaces, widgets y resultados de búsqueda abren su pantalla aunque la app estuviera cerrada.",
          "Notificaciones: la app vuelve a registrarse para recibir avisos push.",
          "Sin conexión: eventos, clientes, productos e inventario muestran los últimos datos guardados, con aviso.",
          "Inventario: las cantidades con decimales se muestran completas, y la lista de compras usa el stock real e incluye los ingredientes de las recetas.",
          "Contrato: la plantilla predeterminada ya no muestra texto de código en lugar de los nombres de las partes.",
          "Fechas: los eventos de hoy ya no aparecen como vencidos por la tarde.",
          "Reseñas: tocar una reseña ya no la publica; solo cambian la visibilidad sus botones.",
          "Contraseña: restablecer la contraseña desde la app vuelve a funcionar.",
          "Diseño: mejoras en iPad y con texto grande, las listas conservan su posición al volver, y se completaron textos en español e inglés.",
          "Versionado: 1.6.1 (build 12)."
        ],
        "android": [],
        "backend": []
      }
    },
    {
      "id": "2026-12-18-mobile-1.6.0-onboarding-team-android17",
      "date": "2026-12-18",
      "title": "Móvil 1.6.0: catálogo inicial, equipo y Android 17",
      "summary": "Release pareado iOS + Android 1.6.0: onboarding con catálogo de ejemplo por tipo de negocio y checklist centrado en la primera cotización, invitaciones nativas al equipo con portal de solo lectura para asistentes, analítica propia de activación y Android apuntando a Android 17 (API 37).",
      "platforms": {
        "web": [],
        "ios": [
          "Onboarding: al empezar eliges tu tipo de negocio y Solennix te propone un catálogo de ejemplo editable para cotizar desde el primer día.",
          "Onboarding: nuevo checklist que te guía hasta enviar tu primera cotización al cliente.",
          "Equipo: invita a tu personal desde la hoja de compartir nativa, con roles sugeridos o escritos a mano y límite de asientos según tu plan.",
          "Asistentes: las cuentas con rol de asistente entran a un portal de solo lectura del equipo en lugar de la app del organizador.",
          "Analítica: la app registra, sin terceros, cuándo exportas una cotización rápida o compartes una cotización o el enlace del portal, para medir la activación.",
          "Privacidad: el manifiesto de privacidad declara la interacción con el producto (analítica propia, vinculada a la cuenta, sin rastreo).",
          "Versionado: 1.6.0 (build 11)."
        ],
        "android": [
          "Onboarding: al empezar eliges tu tipo de negocio y Solennix te propone un catálogo de ejemplo editable para cotizar desde el primer día.",
          "Onboarding: nuevo checklist que te guía hasta enviar tu primera cotización al cliente.",
          "Equipo: invita a tu personal desde la hoja de compartir nativa, con roles sugeridos o escritos a mano y límite de asientos según tu plan.",
          "Asistentes: las cuentas con rol de asistente entran a un portal de solo lectura del equipo en lugar de la app del organizador.",
          "Solicitudes: bandeja unificada de solicitudes públicas con acciones rápidas y vista previa del perfil público.",
          "Analítica: la app registra, sin terceros, cuándo exportas una cotización rápida o compartes el enlace del portal, para medir la activación.",
          "Plataforma: targetSdk 37 (Android 17); en tablets y plegables la app ya no queda forzada a vertical.",
          "Versionado: 1.6.0 (versionCode 13), pareado con iOS."
        ],
        "backend": []
      }
    },
    {
      "id": "2026-07-03-mobile-1.4.0-judgment-day",
      "date": "2026-07-03",
      "title": "Móvil 1.4.0: Judgment Day de calidad — bugs críticos, integridad financiera y endurecimiento",
      "summary": "Release pareado iOS + Android 1.4.0 tras una revisión 'Judgment Day' de la app iOS: corrige un crash de permiso de calendario, filtra URLs en logs de Release, integridad de cálculos financieros (margen, redondeo de pagos), migración versionada de cache y paridad de UX en borrados.",
      "platforms": {
        "web": [],
        "ios": [
          "Crash: se añade NSCalendarsUsageDescription al Info.plist; iOS cerraba la app por violación de TCC al activar la sincronización con el calendario del sistema.",
          "Privacidad: los NSLog se migran a os.Logger; las URLs completas con query params ya no llegan a Console.app ni a los diagnósticos de TestFlight/App Store en builds Release.",
          "Finanzas: el margen del detalle de evento y de la pantalla de finanzas ahora incluye el costo de ingredientes (antes estaba inflado por usar unitCost nil), igualando al formulario y al quick-quote.",
          "Finanzas: el monto de pago manual valida >= 0.01 y se redondea a centavos antes de enviar (política de round2), evitando drift y rechazos de backend.",
          "Finanzas (DRY): los accesores financieros del formulario delegan en EventFinancials.compute() como única fuente de verdad, eliminando la fórmula duplicada que podía divergir.",
          "Persistencia: SwiftData adopts VersionedSchema (SchemaV1) + SchemaMigrationPlan; el próximo cambio de modelo migrará limpio en vez de caer al cache in-memory.",
          "UX: los borrados fallidos en listas pobladas ahora muestran un toast de error en vez de fallar silenciosamente (Events, Clients, Products, Inventory, Staff, StaffTeams, EventFormLinks)."
        ],
        "android": [
          "Versionado: bump a 1.4.0 (versionCode 10) para parear con iOS."
        ],
        "backend": []
      }
    },
    {
      "id": "2026-07-03-ios-1.3.0-widgets-form-polish",
      "date": "2026-07-03",
      "title": "iOS 1.3.0: Widgets funcionales, formulario inteligente y pulido visual",
      "summary": "Los widgets del Dashboard y la pantalla de bloqueo ahora muestran datos reales; el formulario de evento respeta los defaults de contrato y bloquea fechas no disponibles; refinamiento visual integral de marca, estados vacíos y animaciones.",
      "platforms": {
        "web": [],
        "ios": [
          "Widgets: se corrige la persistencia del App Group que dejaba los widgets en blanco y se alambran el flujo de datos, el estado de auth y los disparadores de sincronización.",
          "Widgets: se adopta WidgetStateView en todas las familias con estados vacíos, y se corrige un error off-by-one en el parseo de fecha que mostraba KPIs en cero.",
          "Widgets: se centraliza el parser de fecha de evento (DRY) para que KPIs, próximos eventos y conteos usen el mismo cálculo.",
          "Formulario de evento: las fechas marcadas como no disponibles se deshabilitan en el selector, con aviso en línea y guardia del guardado (paridad con Web/Android).",
          "Formulario de evento: los eventos nuevos ahora respetan el % de anticipo, días de cancelación y % de reembolso configurados en Ajustes (paridad con Web).",
          "Visual: paleta de marca unificada, migración de estados vacíos a ContentUnavailableView nativo, símbolos SF jerárquicos y animaciones con resorte que respetan 'reducir movimiento'.",
          "Navegación: se restaura la última pantalla al reabrir la app (con limpieza al cerrar sesión) y se alinea la pantalla de lanzamiento con el primer contenido.",
          "Live Activity: el color de estado 'completado' pasa a verde para coincidir con la app.",
          "Seguridad: se bloquea completar un evento con saldo pendiente, con diálogo claro mostrando el monto faltante."
        ],
        "android": [],
        "backend": []
      }
    },
    {
      "id": "2026-06-09-backend-low-severity-cleanups",
      "date": "2026-06-09",
      "title": "Backend 1.0.4: Ajustes finales de la auditoría",
      "summary": "Cierre de los ajustes de baja severidad de la auditoría: zona horaria de fechas de pago, privacidad de datos, encabezados HTTP y consistencia del panel.",
      "platforms": {
        "web": [],
        "ios": [],
        "android": [],
        "backend": [
          "Fechas de pago: se registran en la zona horaria configurada (por defecto America/Mexico_City) en lugar de UTC, evitando desfases de día.",
          "Privacidad: los identificadores de proveedores de pago/identidad dejan de exponerse en las respuestas de la API.",
          "Compatibilidad HTTP: el encabezado Retry-After de los límites de tasa usa segundos enteros.",
          "Consistencia: los indicadores del panel se calculan en una transacción de solo lectura para una foto coherente."
        ]
      }
    },
    {
      "id": "2026-06-09-backend-hardening-medium",
      "date": "2026-06-09",
      "title": "Backend 1.0.3: Endurecimiento adicional",
      "summary": "Segunda tanda de remediación de la auditoría: refuerzos de seguridad de severidad media en CSRF, contraseñas, CORS, inicio de sesión con Apple, validación de datos y rendimiento.",
      "platforms": {
        "web": [],
        "ios": [],
        "android": [],
        "backend": [
          "Seguridad: las exenciones de CSRF se evalúan por ruta exacta y no por coincidencia parcial; el inicio de sesión con Apple valida un parámetro de estado contra CSRF.",
          "Contraseñas: se aumenta el costo de hashing (bcrypt) para mayor resistencia ante ataques de fuerza bruta.",
          "CORS: se agrega la cabecera Vary: Origin para evitar contaminación de caché entre orígenes.",
          "Validación: se rechazan URLs de fotos con esquemas no permitidos; las listas paginadas sanean el ordenamiento.",
          "Límites: los endpoints de refresco y cierre de sesión ahora tienen límite de tasa.",
          "Rendimiento: se eliminan consultas N+1 en la carga de equipos de colaboradores y se unifica la normalización de planes."
        ]
      }
    },
    {
      "id": "2026-06-09-backend-security-and-integrity-hardening",
      "date": "2026-06-09",
      "title": "Backend 1.0.2: Endurecimiento de seguridad e integridad",
      "summary": "Remediación de una auditoría de backend: pagos y suscripciones más confiables, integridad de montos, control de acceso reforzado y seguridad de sesión.",
      "platforms": {
        "web": [],
        "ios": [],
        "android": [],
        "backend": [
          "Pagos: los webhooks de Stripe y RevenueCat ahora son idempotentes, evitando dobles cobros de beneficios y correos duplicados ante reintentos.",
          "Suscripciones: el plan del usuario se sincroniza correctamente al reactivarse un pago y al cambiar de tier; se corrige el downgrade de Business que no se aplicaba.",
          "Integridad de montos: el cálculo de cobertura de depósito se hace con precisión de centavos; se valida el total del evento contra sus ítems y se limita cada comprobante de pago al saldo pendiente.",
          "Estado del evento: editar o eliminar un pago reevalúa automáticamente si el evento sigue confirmado.",
          "Control de acceso: el inicio de sesión con Google/Apple respeta el bloqueo de cuenta; se valida el cliente en el portal público de pagos; las reseñas se actualizan solo por su dueño.",
          "Seguridad de sesión: la revocación de tokens falla de forma segura ante errores de base de datos y la rotación de tokens de refresco es atómica.",
          "Límites de plan: la creación de clientes, eventos, productos, inventario y colaboradores aplica los límites de forma atómica, evitando superarlos por condiciones de carrera.",
          "Llaves de firma de subida de archivos separadas del secreto de sesión."
        ]
      }
    },
    {
      "id": "2026-06-09-backend-equipment-availability-fix",
      "date": "2026-06-09",
      "title": "Backend 1.0.1: Corrección de disponibilidad de equipo",
      "summary": "Se corrige el cálculo de disponibilidad de equipo de inventario, que fallaba al crear eventos nuevos y descontaba reservas de eventos de otras fechas.",
      "platforms": {
        "web": [],
        "ios": [],
        "android": [],
        "backend": [
          "Se corrige el crash de la consulta de disponibilidad de equipo al crear un evento nuevo (parámetro sin enlazar).",
          "Se corrige el filtro de fecha/estado: ahora solo se descuenta el equipo reservado por eventos cotizados o confirmados de la misma fecha."
        ]
      }
    },
    {
      "id": "2026-06-08-android-contextual-menus-and-fixes",
      "date": "2026-06-08",
      "title": "Android 1.3.1: Menús contextuales y correcciones de UI",
      "summary": "Se unifican los menús de acciones rápidas (bottom sheets) para todas las listas principales en Android y se corrige el espaciado del teclado en formularios.",
      "platforms": {
        "web": [],
        "ios": [],
        "android": [
          "Se implementa menú contextual (bottom sheet) de acciones rápidas para las listas de Clientes, Productos, Inventario, Colaboradores y Equipos.",
          "Se corrige el bug de espaciado vacío que aparecía arriba del teclado al abrirlo en cualquier formulario.",
          "Se corrigen bugs de navegación y edición en el flujo del formulario de eventos."
        ],
        "backend": []
      }
    },
    {
      "id": "2026-06-03-self-service-account-deletion-and-localization",
      "date": "2026-06-03",
      "title": "Release train móvil 1.3.0: Eliminación de cuenta y localización",
      "summary": "Se introduce la eliminación de cuenta autogestionada para cumplir con normativas de tiendas y la paridad total de localización dinámica en mobile y web.",
      "platforms": {
        "web": [
          "Se implementa la opción de eliminación de cuenta autogestionada en Ajustes.",
          "Admin: Pantalla de detalle de usuario con métricas de adopción y timeline de actividad sin PII.",
          "Admin: Menú contextual de acciones y función de bloquear usuario con motivo obligatorio."
        ],
        "ios": [
          "Se implementa la eliminación de cuenta autogestionada en Ajustes.",
          "Paridad total y traducción dinámica para toda la interfaz (Auth, Configuración, Calendario)."
        ],
        "android": [
          "Se implementa la eliminación de cuenta autogestionada en Ajustes.",
          "Paridad total y traducción dinámica para toda la interfaz (Auth, Configuración, Calendario).",
          "Actualizaciones en las dependencias Gradle y Gradle Wrapper para mayor estabilidad."
        ],
        "backend": [
          "Se añade el endpoint POST /api/user/delete para eliminación de cuenta.",
          "Se añade columna de verificación de email y flujo de verificación administrativa.",
          "Seguridad: Enmascaramiento de emails en logs de auth y sanitización de rutas absolutas de archivos.",
          "Observabilidad: Logs estructurados para flujos de pago públicos y validación de OpenAPI."
        ]
      }
    },
    {
      "id": "2026-05-14-android-prelaunch-hardening",
      "date": "2026-05-14",
      "title": "Android 1.2.0 pre-publicación: hardening y paridad final",
      "summary": "Se completa el hardening previo a publicación de Android 1.2.0 con mejoras de estabilidad, UX en formularios, consistencia visual y mayor confiabilidad de calidad para stores.",
      "platforms": {
        "web": [],
        "ios": [],
        "android": [
          "Se corrige fricción en formularios largos aplicando `imePadding()` en contenedores scrolleables para que el teclado no tape campos ni acciones.",
          "La bandeja de pagos del organizador queda integrada y alineada visualmente (tema y referencias de diseño corregidas).",
          "La generación de PDFs migra a endpoints backend para mejorar consistencia y reducir trabajo pesado en cliente.",
          "Se elimina la acción legacy de WhatsApp en detalle de evento para consolidar el flujo oficial de compartición.",
          "Se refuerza estabilidad de dependencias/build (alineación Hilt-AGP y actualizaciones de toolchain Android).",
          "Se consolida baseline de calidad con batería de tests unitarios en verde y gate de umbral de startup para hardening pre-store."
        ],
        "backend": []
      }
    },
    {
      "id": "2026-05-06-mobile-1-2-0-and-web-1-0-1-release-train",
      "date": "2026-05-06",
      "title": "Release train móvil 1.2.0 + Web 1.0.1",
      "summary": "Se prepara el siguiente release de tiendas con mejoras reales de paridad en búsqueda, disponibilidad de equipo y calendario; Web recibe un patch visible para acompañar el changelog público y el reposicionamiento del producto.",
      "platforms": {
        "web": [
          "La versión declarada de Web sube a 1.0.1 para reflejar el siguiente batch público de mejoras.",
          "La app consume búsqueda de eventos server-backed (`/api/events/search`) y se alinea mejor con mobile en resultados y filtros.",
          "Landing, Help y changelog público quedan listos como superficie coherente de comunicación del release."
        ],
        "ios": [
          "iOS sube a 1.2.0 (build 7) con búsqueda de eventos apoyada en backend y mejor coherencia de resultados.",
          "Calendario gana paridad funcional con filtro por estado, exportación iCal, retry y navegación refinada.",
          "Se recuperan widgets clave del Dashboard y se corrige el guardado de ajustes de stock."
        ],
        "android": [
          "Android sube a 1.2.0 (versionCode 6) con búsqueda server-backed y disponibilidad de equipo integrada al flujo de eventos.",
          "Calendario alcanza paridad con estado, iCal, retry, FAB y navegación desde eventos.",
          "Los formularios scrolleables usan `imePadding()` para evitar que el teclado tape acciones o campos."
        ],
        "backend": [
          "El backend mantiene 1.0.0 como versión canónica del API en este release train.",
          "Las apps consumen capacidades ya presentes en el API actual para `/api/events/search`, disponibilidad de equipo y exportación iCal."
        ]
      }
    },
    {
      "id": "2026-05-04-web-backend-1-0-0-and-help-polish",
      "date": "2026-05-04",
      "title": "Baseline 1.0.0 para Web y Backend + Help alineado al diseño",
      "summary": "Web y Backend quedan formalmente en 1.0.0 bajo el manifest canónico, con changelog oficial regenerado y Help Center visualmente alineado al sistema de diseño.",
      "platforms": {
        "web": [
          "La versión pública de Web sube a 1.0.0 y queda gobernada desde versioning/releases.json + web/package.json.",
          "About deja de hardcodear la versión y consume el valor generado desde changelog.generated.ts.",
          "Help Center adopta tokens del design system (bg/card/border/text/primary) para respetar light/dark theme y consistencia visual con el resto de la app."
        ],
        "ios": [],
        "android": [],
        "backend": [
          "backend/VERSION sube a 1.0.0 como referencia estable del API en producción.",
          "La documentación de arquitectura backend deja explícito que backend/VERSION, no go.mod, es la fuente de verdad para versionado del servicio."
        ]
      }
    },
    {
      "id": "2026-05-03-platform-parity-and-stability",
      "date": "2026-05-03",
      "title": "Paridad de flujo de eventos y estabilidad general",
      "summary": "Se consolidaron mejoras de UX y fixes criticos en mobile y web para formulario, pagos y PDFs.",
      "platforms": {
        "web": [
          "Fix de descuento en PDF de contrato/cotizacion para que coincida con Finanzas.",
          "Confirmacion antes de eliminar productos, extras, equipo o insumos.",
          "Alerta inline de sobrestock en equipamiento en formulario de evento."
        ],
        "ios": [
          "Fix de crash al eliminar extra o insumo vacio en formulario de evento.",
          "Fix de descuento en PDF de contrato para mantener consistencia con pantalla financiera.",
          "Paridad de UI de equipamiento con alerta de sobrestock no bloqueante."
        ],
        "android": [
          "Boton Liquidar en pagos para autocompletar saldo pendiente.",
          "Confirmacion previa para eliminar pagos.",
          "Generacion de PDF en segundo plano para evitar congelamiento de UI."
        ],
        "backend": [
          "Contratos de API y reglas de negocio alineados con los fixes de descuentos y pagos.",
          "Refuerzo de consistencia para calculos mostrados en clientes API."
        ]
      }
    },
    {
      "id": "2026-10-27-ios-1.5.1-subscriptions-and-event-dates",
      "date": "2026-10-27",
      "title": "iOS 1.5.1: suscripciones vinculadas a la cuenta y fechas exactas en la lista de eventos",
      "summary": "Fix de compras anonimas en RevenueCat (las compras se asocian a la cuenta al iniciar sesion) y del desfase de un dia en las fechas de la lista de eventos.",
      "platforms": {
        "ios": [
          "Suscripciones: AuthManager.onSessionStart conecta SubscriptionManager.login al iniciar sesion (email/Apple/Google/invitacion de equipo); las compras ya no quedan como $RCAnonymousID y el plan se activa (caso prod RJ COMPANY 22/10).",
          "Eventos: los formatters de display de la lista (formattedDisplayDate/formattedShortDate) ahora se fijan a UTC, igualando el contrato parse UTC; antes mostraban la fecha un dia antes en zonas UTC-negativas.",
          "Test de regresion EventListViewDateDisplayTests cubre el round-trip parse->display.",
          "Bump RevenueCat SDK 5.99.0."
        ]
      }
    }
  ]
} as const;
