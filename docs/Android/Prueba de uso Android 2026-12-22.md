# Prueba de uso Android — 2026-12-22

Recorrido de la app como una persona usuaria normal: celular en español (México), cuenta de prueba plan Pro, servidor y base de datos locales.

- **Versión probada:** `main` en `cc3b0058`. Los dos fallos de «Ya resueltos» se repitieron sobre `875f4326` (#1490). El fallo del checklist (A9) también se repitió ahí y sigue. El resto no se volvió a probar en esa versión, pero #1490 solo toca el guardado del evento.
- **[P]** = reproducido en pantalla o comprobado en la base de datos. **[C]** = visto solo en el código.

## Ya resueltos en `main` (#1490), comprobados

1. Cambiar productos de un evento guardado daba «total_amount mismatch». Ahora guarda y el total es correcto.
2. Quitar a todo el personal de un evento no se guardaba. Ahora sí.

## A. Graves: dinero, datos perdidos o función rota

> **Estado:** los 11 están corregidos en la rama `fix/android-day-to-day-blockers`, aún sin publicar, y comprobados en el emulador. La tabla describe cómo fallaban antes.

| # | Qué pasa | Dónde |
|---|---|---|
| A1 | **[P] Los montos con coma se guardan mal.** «1,500» queda en $1.50 en pagos, extras y costo de personal. Al responder una solicitud, «65,000» le envió al cliente una cotización de **65 MXN**. [C] Mismo código en descuento por producto e insumos. | `PaymentModal.kt:178`, `EventFormExtrasStep.kt:241,259`, `EventFormStaffAssignmentCard.kt:180`, `RequestDetailScreen.kt:~411`, `EventFormProductSelectionItem.kt:215`, `EventFormSuppliesSection.kt:319` |
| A2 | **[P] Poner el celular en inglés cambia la moneda de la cuenta a USD**, también en el servidor, sin preguntar. $227,616 pesos se ven como «USD227,616 USD». Vuelve a MXN al regresar al español. [C] Los eventos creados mientras tanto pueden quedar en USD. iOS tiene un componente equivalente: revisarlo. | `LanguageReporter.kt` (`currentCurrencyProvider`), `crud_handler.go:874` |
| A3 | **[P] Borrados que no se borran.** La app dice «eliminado», pero borra después (30 s en eventos, 5 s en productos). Si sales antes de la pantalla, no se borra. En productos, borrar dos seguidos cancela el primero, que reaparece. [C] Inventario usa la misma espera. | `EventListViewModel.kt:~401`, `ProductListViewModel.kt:155`, `InventoryListViewModel.kt:194` |
| A4 | **[P] No se pueden agregar insumos a un evento.** La sección existe, pero nadie la muestra; se quitó en `03cf8a00` (#303). | `EventFormSuppliesSection.kt:54` |
| A5 | **[P] La lista de compras siempre sale vacía** si el evento solo tiene productos: ignora sus ingredientes. [C] El PDF del servidor hace lo mismo. | `EventDetailShoppingContractStaffScreens.kt:82`, `pdf_handler.go:379` |
| A6 | **[P] Responder una reseña siempre falla** (error 500), con aviso en inglés. Es del servidor, así que afecta a cualquier plataforma. Falta convertir el tipo de la fecha en la consulta. | `event_review_repo.go:296` |
| A7 | **[P] Convertir una solicitud en evento abre una pantalla en blanco**, y «Ver evento» también. El evento sí se crea y aparece al refrescar la lista: la app no lo pide al servidor. | Detalle del evento |
| A8 | **[P] Con el teclado abierto** no responden los controles al registrar un pago, y al elegir cliente el teclado tapa el buscador y los resultados. | `PaymentModal.kt:92`, `EventFormGeneralInfoStep.kt:254`; [C] `ProductFormScreen.kt:830` |
| A9 | **[P] «Incluir en checklist» encendido se guarda apagado.** | `EventRepository.kt:495` con `encodeDefaults = false` (`KtorClient.kt:29`) |
| A10 | **[P] Cotización rápida: no se puede borrar un precio.** Al corregir «1» por «1500» queda 15001. No admite decimales y «1,500» queda en 1. | `QuickQuoteViewModel.kt:277,311,322` |
| A11 | **[P] Pagos sin control:** «1,500.50» no hace nada ni avisa; acepta $99,999 sobre un saldo de $22,498. | `PaymentModal.kt` |

## B. Medios: confunden o hacen perder tiempo

- **[P]** Tras «Pedir info» en una solicitud, «Responder» sigue visible pero falla, con el error en inglés detrás del diálogo. «Pedir info» se envía al instante, sin texto ni confirmación.
- **[P]** Con el correo sin verificar, el ingreso dice «No tenés permisos para realizar esta acción» y no ofrece reenviar la verificación.
- **[P]** Al pasar a Pro, los límites del plan básico siguen hasta reiniciar la app.
- **[P]** Editar un evento y salir sin tocar nada avisa «Tienes cambios sin guardar» (`EventFormViewModel.isDirty` mira si hay datos, no si cambiaron).
- **[P]** «Recuperar contraseña» muestra el error del ingreso anterior y no conserva el correo.
- **[P]** Sin confirmación: cancelar un evento confirmado, borrar una foto y cerrar sesión.
- **[P]** Sin aviso: crear evento (lleva a Inicio), duplicar evento, fallo al subir foto sin internet.
- **[P]** Sin internet, la utilidad muestra 93 % en vez de 83 %; un pago fallido avisa unos 8 s después y se pierde lo escrito.
- **[P]** Buscar «ramirez» no encuentra a «Ramírez» en Eventos.
- **[P]** Contrato: queda «[Ciudad del contrato]», falta la cláusula Séptima, «anticipo de $0.00» y no lista los extras.
- **[P]** PDF: archivos con nombre en código, títulos tapados por la tabla, columnas desalineadas.
- **[P]** Perfil público: el portafolio pide escribir la «URL de la foto» en lugar de abrir la galería; «Guardar» está al final de un formulario muy largo.
- **[P]** Precio «3,500» en un producto desactiva Guardar sin explicar por qué.
- **[P]** «Ventas netas» incluye IVA; «Total gastado» del cliente incluye cotizaciones.
- **[P]** El borrado de evento ofrece «Deshacer» y a la vez dice que no se puede deshacer; el botón «+» tapa «Deshacer».

## C. Textos, fechas e idioma

- **[P]** Fechas y horas crudas: «2026-12-30», «18:00:00», «2026-12-22T11:00:41.402589-06:00»; montos «65000 MXN».
- **[C]** Al menos 108 textos en voseo («Gestioná», «Ingresá») para un público mexicano.
- **[P]** Los mensajes del servidor y el catálogo inicial salen en inglés (la app no envía el idioma).
- **[P]** «%%» doble: «Ahorrá 40%%», «Descuento (%%)».
- **[P]** Calendario: las personas aparecen como dinero, «$8» (`CalendarEventItem.kt:132`).
- **[P]** En inglés quedan en español «Lista», «Calendario», «Hoy», los días de la semana, «Fechas bloqueadas» y «ABR». [C] Faltan 29 traducciones.
- **[P]** «Configuración» abre «Ajustes»; «Ingredientes» y «Insumo consumible» nombran lo mismo.

## D. Diseño: alineación, tamaño y posición

- **[P]** Diálogos, menús y hojas en color lavanda, ajeno a la marca (faltan los colores `surfaceContainer*` en `SolennixColorScheme.kt`).
- **[P]** El botón «+» tapa montos y etiquetas en Inicio, Eventos, Productos e Inventario. Con su menú abierto, «atrás» sale de la app y los textos no se pueden tocar.
- **[P]** Detalle del evento: la flecha de cada tarjeta queda debajo del título y no a la derecha; «Personal» queda solo en su fila.
- **[P]** Formulario de evento: gran hueco vacío sobre «Agregar producto / extra / equipamiento».
- **[P]** Asignar personal: «Rol en este evento (opcional)» ocupa tres líneas y queda más alto que «Costo»; el cuarto estado se corta.
- **[P]** Inicio: las tarjetas de resumen no se alinean con el resto y su subtítulo se corta; «Nuevo cliente» usa un azul ajeno a la marca.
- **[P]** Ajustes: las tarjetas van de borde a borde y en las demás pantallas tienen margen.
- **[P]** Para salir hay × en Comprobantes y Solicitudes, ← en Reseñas y nada en Personal.
- **[P]** «Eliminar cuenta» tiene una cabecera más alta que las demás.
- **[P]** «Confirmado» es verde en el detalle y azul en la lista.
- **[P]** Fotos: la × cubre un tercio de la miniatura.
- **[P]** Calendario: con seis semanas se corta el día 31; el día seleccionado oculta su punto.
- **[P]** Letra grande: en Inventario «Champaña» se parte en «Cha / mpa / ña» y en el formulario «Productos» en «Producto / s».
- **[P]** Tableta: usable, pero solo estira la vista de celular.

## Lo que funcionó bien

Crear eventos con descuento e IVA (cálculos correctos), horarios que pasan de medianoche, fechas bloqueadas, checklist, equipo, fotos con internet, duplicar, comprobantes (aprobar crea el pago), portal del cliente, enlaces de solicitud, alta de clientes y personal, inventario, exportar CSV, opciones del perfil público, fecha del pago a las 20:00, modo oscuro, pantalla pequeña y sesión tras reiniciar. No vi ningún cierre inesperado.

## Sin probar

Compra real de suscripción, ingreso con Google, correos y notificaciones reales, widgets, cámara, cambio efectivo de contraseña, borrado efectivo de la cuenta y teléfono físico.
