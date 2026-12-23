package i18n

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

type contextKey string

const (
	LocaleContextKey contextKey = "locale"
	DefaultLocale    string     = "es"
	NoContextLocale  string     = "en"
)

var catalogs = map[string]map[string]string{
	"es": {
		"common.invalid_request_body":                "Cuerpo de solicitud invalido",
		"auth.required":                              "Autenticacion requerida",
		"auth.service_unavailable":                   "Servicio no disponible temporalmente",
		"auth.token_revoked":                         "El token fue revocado",
		"auth.token_invalid_or_expired":              "Token invalido o expirado",
		"auth.user_not_found":                        "Usuario no encontrado",
		"auth.admin_required":                        "Se requiere acceso de administrador",
		"auth.invalid_request_body":                  "Cuerpo de solicitud invalido",
		"auth.email_password_name_required":          "Email, contraseña y nombre son obligatorios",
		"auth.invalid_email_format":                  "Formato de email invalido",
		"auth.name_too_long":                         "El nombre no debe exceder 255 caracteres",
		"auth.email_registered":                      "Email ya registrado",
		"auth.email_not_verified":                    "Debes verificar tu correo antes de iniciar sesion",
		"auth.token_required":                        "Token obligatorio",
		"auth.email_verification_sent":               "Te enviamos un enlace para verificar tu correo",
		"auth.email_verified_success":                "Correo verificado correctamente",
		"auth.email_verification_invalid_or_expired": "Token de verificacion invalido o expirado",
		"auth.email_verification_resent_if_exists":   "Si el correo existe y no esta verificado, se envio un nuevo enlace",
		"auth.email_verification_resend_limited":     "Debes esperar antes de solicitar otro enlace",
		"auth.internal_server_error":                 "Error interno del servidor",
		"auth.create_account_failed":                 "No se pudo crear la cuenta",
		"auth.email_password_required":               "Email y contrasena son obligatorios",
		"auth.invalid_credentials":                   "Email o contrasena invalidos",
		"auth.invalid_credentials_generic":           "Credenciales invalidas",
		"auth.account_blocked":                       "Tu cuenta esta bloqueada",
		"unlock_request.invalid_body":                "Solicitud invalida",
		"unlock_request.invalid_token":               "El enlace para solicitar la revision vencio. Inicia sesion de nuevo para obtener uno nuevo.",
		"unlock_request.invalid_reason":              "Contanos el motivo en al menos 20 caracteres (maximo 2000).",
		"unlock_request.not_blocked":                 "Tu cuenta no esta bloqueada. Ya podes iniciar sesion.",
		"unlock_request.already_pending":             "Ya tenes una solicitud en revision. Te avisaremos por correo.",
		"unlock_request.too_many":                    "Alcanzaste el limite de solicitudes. Intenta de nuevo mas adelante.",
		"email.unlock_request.approved.subject":      "Tu cuenta de Solennix fue reactivada",
		"email.unlock_request.approved.body":         "Revisamos tu solicitud y reactivamos tu cuenta. Ya podes iniciar sesion normalmente.",
		"email.unlock_request.approved.cta":          "Iniciar sesion",
		"email.unlock_request.rejected.subject":      "Revisamos tu solicitud en Solennix",
		"email.unlock_request.rejected.body":         "Revisamos tu solicitud y, por ahora, tu cuenta sigue bloqueada. Si tenes mas informacion, podes responder a este correo.",
		"auth.account_deleted":                       "Tu cuenta fue eliminada",
		"auth.logged_out_success":                    "Sesion cerrada correctamente",
		"auth.forgot_password_if_exists":             "Si el email existe, se envio un enlace para restablecer la contrasena",
		"auth.token_password_required":               "Token y contrasena son obligatorios",
		"auth.token_new_password_required":           "Token y nueva contrasena son obligatorios",
		"auth.invite_token_invalid":                  "Token de invitacion invalido",
		"auth.invite_already_used":                   "La invitacion ya fue usada o revocada",
		"auth.invite_expired":                        "La invitacion expiro",
		"auth.invite_email_taken":                    "El email de la invitacion ya tiene una cuenta",
		"auth.invite_accept_failed":                  "No se pudo aceptar la invitacion",
		"auth.reset_token_already_used":              "El token de restablecimiento ya fue usado",
		"auth.reset_token_invalid_or_expired":        "Token de restablecimiento invalido o expirado",
		"auth.update_password_failed":                "No se pudo actualizar la contrasena",
		"auth.password_reset_success":                "Contrasena restablecida correctamente",
		"auth.current_new_password_required":         "Contrasena actual y nueva contrasena son obligatorias",
		"auth.current_password_incorrect":            "La contrasena actual es incorrecta",
		"auth.password_changed_success":              "Contrasena cambiada correctamente",
		"auth.id_token_required":                     "id_token es obligatorio",
		"auth.google_token_invalid":                  "Token de Google invalido",
		"auth.google_link_failed":                    "No se pudo vincular la cuenta de Google",
		"auth.profile_update_failed":                 "No se pudo actualizar el perfil",
		"auth.contract_template_invalid":             "Plantilla de contrato invalida",
		"auth.password_strength":                     "La contrasena debe tener al menos 8 caracteres e incluir mayusculas, minusculas, un digito y un simbolo",
		"auth.password_max_length":                   "La contrasena no debe exceder 128 caracteres",
		"auth.password_breached":                     "Esta contrasena aparece en filtraciones conocidas. Elige una diferente",
		"email.password_reset.subject":               "Recuperacion de contrasena - Solennix",
		"email.welcome.subject":                      "¡Bienvenido a Solennix! 🎉",
		"email.verification.subject":                 "Verifica tu correo - Solennix",
		"email.payment_receipt.subject":              "Pago registrado: %s",
		"email.collaborator_assigned.subject":        "%s te asigno a un evento",
		"email.subscription_confirmation.subject":    "Tu plan %s esta activo - Solennix",
		"email.verification_reminder.subject":        "Confirmá tu correo para entrar a Solennix",
		"email.verification_reminder.final_subject":  "Último recordatorio: confirmá tu correo en Solennix",
		"email.activation.first_quote.subject":       "Tu primera cotización en 2 minutos",
		"email.activation.share_link.subject":        "Enterate cuando tu cliente mira tu propuesta",
		"email.activation.need_help.subject":         "¿Te ayudamos a arrancar con Solennix?",
		"email.reengagement.pending.subject":         "Tenés eventos y cotizaciones pendientes en Solennix",
		"email.reengagement.generic.subject":         "¿Una consulta nueva? Cotizala en 2 minutos",
		"email.portal_viewed.subject":                "%s abrió el portal de su evento",
		"email.inactivity_warning.stage1.subject":    "Tu cuenta en Solennix lleva 90 días inactiva",
		"email.inactivity_warning.stage2.subject":    "Recordatorio: 120 días sin actividad en Solennix",
		"email.inactivity_warning.stage3.subject":    "Última advertencia: Tu cuenta de Solennix será suspendida pronto",
		"email.password_reset.greeting":              "Hola {{.UserName}},",
		"email.password_reset.instructions":          "Recibimos una solicitud para restablecer la contraseña de tu cuenta en Solennix.",
		"email.password_reset.cta":                   "Restablecer Contraseña",
		"email.password_reset.expiry":                "Este enlace es válido por 1 hora.",
		"email.password_reset.ignore":                "Si no solicitaste restablecer tu contraseña, puedes ignorar este correo.",
		"email.welcome.greeting":                     "Hola {{.UserName}},",
		"email.welcome.title":                        "Bienvenido a Solennix. Tu cuenta fue creada exitosamente.",
		"email.welcome.description":                  "Solennix te ayuda a gestionar eventos de forma profesional: clientes, cotizaciones, inventario y pagos.",
		"email.welcome.step1":                        "Agrega tu primer cliente",
		"email.welcome.step2":                        "Crea tu catalogo de productos",
		"email.welcome.step3":                        "Registra tu primer evento",
		"email.welcome.cta":                          "Ir al Dashboard",
		"email.welcome.help":                         "Si tienes dudas, estamos aqui para ayudarte.",
		"email.verification.greeting":                "Hola {{.UserName}},",
		"email.verification.instructions":            "Gracias por registrarte. Para activar tu cuenta, verifica tu correo usando el siguiente enlace.",
		"email.verification.cta":                     "Verificar correo",
		"email.verification.expiry":                  "Este enlace es valido por 24 horas.",
		"email.verification.ignore":                  "Si no creaste esta cuenta, puedes ignorar este mensaje.",
		"validation.max_length":                      "no debe exceder %d caracteres",
		"validation.min_one":                         "debe ser al menos 1",
		"validation.min_zero":                        "debe ser mayor o igual a 0",
		"validation.range_percent":                   "debe estar entre 0 y 100",
		"validation.discount_percent_range":          "debe estar entre 0 y 100 para descuentos porcentuales",
		"validation.discount_exceeds_price":          "no puede ser mayor que el precio unitario",
		"validation.greater_than_zero":               "debe ser mayor que 0",
		"validation.min_payment_amount":              "debe ser al menos 0.01",
		"validation.required":                        "es obligatorio",
		"validation.invalid_email":                   "formato de email invalido",
		"validation.event_status_enum":               "debe ser uno de: quoted, confirmed, completed, cancelled",
		"validation.payment_method_enum":             "debe ser uno de: cash, transfer, card, check, other",
		"crud.fetch_clients_failed":                  "No se pudieron obtener los clientes",
		"crud.invalid_client_id":                     "ID de cliente invalido",
		"crud.client_not_found":                      "Cliente no encontrado",
		"crud.fetch_user_limits_failed":              "No se pudieron obtener los limites del usuario",
		"crud.verify_client_limits_failed":           "No se pudieron verificar los limites de clientes",
		"crud.create_client_failed":                  "No se pudo crear el cliente",
		"crud.update_client_failed":                  "No se pudo actualizar el cliente",
		"crud.invalid_client_id_param":               "client_id invalido",
		"crud.fetch_events_failed":                   "No se pudieron obtener los eventos",
		"crud.invalid_start_date":                    "Fecha inicial invalida",
		"crud.invalid_end_date":                      "Fecha final invalida",
		"crud.invalid_today":                         "Fecha de hoy invalida",
		"crud.fetch_upcoming_events_failed":          "No se pudieron obtener los eventos proximos",
		"crud.invalid_status_value":                  "Valor de estado invalido",
		"crud.invalid_from_date_format":              "Formato de fecha 'from' invalido (usar YYYY-MM-DD)",
		"crud.invalid_to_date_format":                "Formato de fecha 'to' invalido (usar YYYY-MM-DD)",
		"crud.search_filters_required":               "Se requiere al menos un filtro de busqueda (q, status, from, to, client_id)",
		"crud.search_events_failed":                  "No se pudieron buscar eventos",
		"crud.invalid_event_id":                      "ID de evento invalido",
		"crud.event_not_found":                       "Evento no encontrado",
		"crud.event_complete_balance_remaining":      "No se puede completar: quedan $%.2f por cobrar",
		"plan.limit_exceeded":                        "Has alcanzado el limite de tu plan. Actualiza a Pro para continuar.",
		"rate_limit.too_many_requests":               "Demasiadas solicitudes en poco tiempo. Espera un momento e intenta de nuevo.",
		"dashboard.fetch_kpis_failed":                "No se pudieron obtener los KPIs del dashboard",
		"dashboard.invalid_period":                   "Periodo invalido. Debe ser 'month', 'quarter' o 'year'",
		"dashboard.fetch_revenue_chart_failed":       "No se pudo obtener el grafico de ingresos",
		"dashboard.invalid_scope":                    "Ambito invalido. Debe ser 'month' o 'all'",
		"dashboard.fetch_events_by_status_failed":    "No se pudieron obtener los eventos por estado",
		"dashboard.fetch_top_clients_failed":         "No se pudieron obtener los mejores clientes",
		"dashboard.fetch_product_demand_failed":      "No se pudo obtener la demanda de productos",
		"dashboard.fetch_forecast_failed":            "No se pudo obtener el pronostico",
		"dashboard.fetch_summary_failed":             "No se pudo obtener el resumen del dashboard",
		"dashboard.fetch_attention_failed":           "No se pudieron obtener los items de atencion",
		"staff.search_failed":                        "No se pudo buscar el personal",
		"staff.fetch_failed":                         "No se pudo obtener el personal",
		"staff.invalid_id":                           "ID de personal invalido",
		"staff.not_found":                            "Personal no encontrado",
		"staff.verify_limits_failed":                 "No se pudieron verificar los limites de personal",
		"staff.create_failed":                        "No se pudo crear el personal",
		"staff.update_failed":                        "No se pudo actualizar el personal",
		"staff.availability_date_required":           "Se requiere date o (start,end)",
		"staff.invalid_start_date":                   "fecha inicial invalida, usar YYYY-MM-DD",
		"staff.invalid_end_date":                     "fecha final invalida, usar YYYY-MM-DD",
		"staff.end_before_start":                     "la fecha final debe ser posterior o igual a la inicial",
		"staff.fetch_availability_failed":            "No se pudo obtener la disponibilidad",
		"staff.invite_not_configured":                "El soporte de invitaciones no esta configurado",
		"staff.fetch_user_failed":                    "No se pudo obtener el usuario",
		"staff.team_member_plan_required":            "El acceso de miembro de equipo esta disponible en los planes Pro y Business",
		"staff.invalid_target_role":                  "target_role debe ser uno de: team_member, assistant",
		"staff.assistant_plan_required":              "El acceso de asistente esta disponible en el plan Business",
		"staff.invite_email_required":                "El personal debe tener un email antes de enviar una invitacion",
		"staff.create_invite_token_failed":           "No se pudo crear el token de invitacion",
		"staff.create_invite_failed":                 "No se pudo crear la invitacion",
		"staff.revoke_invite_failed":                 "No se pudo revocar la invitacion",
		"staff.team_member_access_required":          "Se requiere acceso de miembro de equipo",
		"staff.portal_scope_failed":                  "No se pudo resolver el acceso al portal",
		"staff.portal_no_team_link":                  "No tienes un equipo vinculado",
		"staff.plan_expired":                         "Tu plan ha expirado; renuevalo para invitar colaboradores",
		"staff.fetch_assignments_failed":             "No se pudieron obtener las asignaciones",
		"staff.invalid_assignment_id":                "ID de asignacion invalido",
		"staff.invalid_response_value":               "response debe ser uno de: accept, decline",
		"staff.assignment_not_found":                 "Asignacion no encontrada",
		"staff.assignment_forbidden":                 "La asignacion no pertenece al usuario actual",
		"staff.assignment_not_pending":               "La asignacion ya no esta pendiente",
		"staff.offer_already_filled":                 "El cupo de la oferta ya fue tomado",
		"staff.update_assignment_failed":             "No se pudo actualizar la respuesta de la asignacion",
		"staff.fetch_execution_state_failed":         "No se pudo obtener el estado de ejecucion",
		"staff.quick_note_too_long":                  "quick_note es demasiado largo",
		"staff.save_execution_state_failed":          "No se pudo guardar el estado de ejecucion",
		"staff.invalid_timeline_limit":               "limit debe ser un entero entre 1 y 200",
		"staff.fetch_timeline_failed":                "No se pudo obtener la linea de tiempo",
		"staff.invalid_timeline_item_id":             "ID de item de linea de tiempo invalido",
		"staff.mark_timeline_read_failed":            "No se pudieron marcar los items como leidos",
	},
	"en": {
		"common.invalid_request_body":                "Invalid request body",
		"auth.required":                              "Authentication required",
		"auth.service_unavailable":                   "Service temporarily unavailable",
		"auth.token_revoked":                         "Token has been revoked",
		"auth.token_invalid_or_expired":              "Invalid or expired token",
		"auth.user_not_found":                        "User not found",
		"auth.admin_required":                        "Admin access required",
		"auth.invalid_request_body":                  "Invalid request body",
		"auth.email_password_name_required":          "Email, password, and name are required",
		"auth.invalid_email_format":                  "Invalid email format",
		"auth.name_too_long":                         "Name must not exceed 255 characters",
		"auth.email_registered":                      "Email already registered",
		"auth.email_not_verified":                    "You must verify your email before signing in",
		"auth.token_required":                        "Token is required",
		"auth.email_verification_sent":               "We sent you an email verification link",
		"auth.email_verified_success":                "Email verified successfully",
		"auth.email_verification_invalid_or_expired": "Invalid or expired email verification token",
		"auth.email_verification_resent_if_exists":   "If the email exists and is unverified, a new link was sent",
		"auth.email_verification_resend_limited":     "Wait before requesting another verification link",
		"auth.internal_server_error":                 "Internal server error",
		"auth.create_account_failed":                 "Failed to create account",
		"auth.email_password_required":               "Email and password are required",
		"auth.invalid_credentials":                   "Invalid email or password",
		"auth.invalid_credentials_generic":           "Invalid credentials",
		"auth.account_blocked":                       "Account is blocked",
		"unlock_request.invalid_body":                "Invalid request",
		"unlock_request.invalid_token":               "The review link expired. Sign in again to get a new one.",
		"unlock_request.invalid_reason":              "Tell us the reason in at least 20 characters (2000 max).",
		"unlock_request.not_blocked":                 "Your account is not blocked. You can sign in now.",
		"unlock_request.already_pending":             "You already have a request under review. We will email you.",
		"unlock_request.too_many":                    "You reached the request limit. Please try again later.",
		"email.unlock_request.approved.subject":      "Your Solennix account was reactivated",
		"email.unlock_request.approved.body":         "We reviewed your request and reactivated your account. You can sign in as usual.",
		"email.unlock_request.approved.cta":          "Sign in",
		"email.unlock_request.rejected.subject":      "We reviewed your Solennix request",
		"email.unlock_request.rejected.body":         "We reviewed your request and, for now, your account stays blocked. If you have more information, you can reply to this email.",
		"auth.account_deleted":                       "Account has been deleted",
		"auth.logged_out_success":                    "Logged out successfully",
		"auth.forgot_password_if_exists":             "If the email exists, a password reset link has been sent",
		"auth.token_password_required":               "Token and password are required",
		"auth.token_new_password_required":           "Token and new password are required",
		"auth.invite_token_invalid":                  "Invalid invite token",
		"auth.invite_already_used":                   "Invite has already been used or revoked",
		"auth.invite_expired":                        "Invite has expired",
		"auth.invite_email_taken":                    "Invite email already has an account",
		"auth.invite_accept_failed":                  "Failed to accept invite",
		"auth.reset_token_already_used":              "Reset token has already been used",
		"auth.reset_token_invalid_or_expired":        "Invalid or expired reset token",
		"auth.update_password_failed":                "Failed to update password",
		"auth.password_reset_success":                "Password reset successfully",
		"auth.current_new_password_required":         "Current password and new password are required",
		"auth.current_password_incorrect":            "Current password is incorrect",
		"auth.password_changed_success":              "Password changed successfully",
		"auth.id_token_required":                     "id_token is required",
		"auth.google_token_invalid":                  "Invalid Google ID token",
		"auth.google_link_failed":                    "Failed to link Google account",
		"auth.profile_update_failed":                 "Failed to update profile",
		"auth.contract_template_invalid":             "Invalid contract template",
		"auth.password_strength":                     "Password must be at least 8 characters and contain at least one uppercase letter, one lowercase letter, one digit, and one symbol",
		"auth.password_max_length":                   "Password must not exceed 128 characters",
		"auth.password_breached":                     "This password appears in known data breaches. Choose a different one",
		"email.password_reset.subject":               "Password reset - Solennix",
		"email.welcome.subject":                      "Welcome to Solennix",
		"email.verification.subject":                 "Verify your email - Solennix",
		"email.payment_receipt.subject":              "Payment registered: %s",
		"email.collaborator_assigned.subject":        "%s assigned you to an event",
		"email.subscription_confirmation.subject":    "Your %s plan is active - Solennix",
		"email.verification_reminder.subject":        "Confirm your email to get into Solennix",
		"email.verification_reminder.final_subject":  "Last reminder: confirm your email for Solennix",
		"email.activation.first_quote.subject":       "Your first quote in 2 minutes",
		"email.activation.share_link.subject":        "Know when your client looks at your proposal",
		"email.activation.need_help.subject":         "Can we help you get started with Solennix?",
		"email.reengagement.pending.subject":         "You have pending events and quotes in Solennix",
		"email.reengagement.generic.subject":         "New inquiry? Quote it in 2 minutes",
		"email.portal_viewed.subject":                "%s opened their event portal",
		"email.inactivity_warning.stage1.subject":    "Your Solennix account has been inactive for 90 days",
		"email.inactivity_warning.stage2.subject":    "Reminder: 120 days of inactivity on Solennix",
		"email.inactivity_warning.stage3.subject":    "Final warning: Your Solennix account will be suspended soon",
		"email.password_reset.greeting":              "Hi {{.UserName}},",
		"email.password_reset.instructions":          "We received a request to reset your Solennix account password.",
		"email.password_reset.cta":                   "Reset password",
		"email.password_reset.expiry":                "This link is valid for 1 hour.",
		"email.password_reset.ignore":                "If you did not request this password reset, you can ignore this email.",
		"email.welcome.greeting":                     "Hi {{.UserName}},",
		"email.welcome.title":                        "Welcome to Solennix. Your account has been created successfully.",
		"email.welcome.description":                  "Solennix helps you manage events professionally: clients, quotes, inventory and payments.",
		"email.welcome.step1":                        "Add your first client",
		"email.welcome.step2":                        "Create your product catalog",
		"email.welcome.step3":                        "Register your first event",
		"email.welcome.cta":                          "Go to Dashboard",
		"email.welcome.help":                         "If you have any questions, we are here to help.",
		"email.verification.greeting":                "Hi {{.UserName}},",
		"email.verification.instructions":            "Thanks for signing up. To activate your account, please verify your email using the link below.",
		"email.verification.cta":                     "Verify email",
		"email.verification.expiry":                  "This link is valid for 24 hours.",
		"email.verification.ignore":                  "If you did not create this account, you can ignore this message.",
		"validation.max_length":                      "must not exceed %d characters",
		"validation.min_one":                         "must be at least 1",
		"validation.min_zero":                        "must be greater than or equal to 0",
		"validation.range_percent":                   "must be between 0 and 100",
		"validation.discount_percent_range":          "must be between 0 and 100 for percentage discounts",
		"validation.discount_exceeds_price":          "must not exceed the unit price",
		"validation.greater_than_zero":               "must be greater than 0",
		"validation.min_payment_amount":              "must be at least 0.01",
		"validation.required":                        "is required",
		"validation.invalid_email":                   "invalid email format",
		"validation.event_status_enum":               "must be one of: quoted, confirmed, completed, cancelled",
		"validation.payment_method_enum":             "must be one of: cash, transfer, card, check, other",
		"crud.fetch_clients_failed":                  "Failed to fetch clients",
		"crud.invalid_client_id":                     "Invalid client ID",
		"crud.client_not_found":                      "Client not found",
		"crud.fetch_user_limits_failed":              "Failed to fetch user limits",
		"crud.verify_client_limits_failed":           "Failed to verify client limits",
		"crud.create_client_failed":                  "Failed to create client",
		"crud.update_client_failed":                  "Failed to update client",
		"crud.invalid_client_id_param":               "Invalid client_id",
		"crud.fetch_events_failed":                   "Failed to fetch events",
		"crud.invalid_start_date":                    "Invalid start date",
		"crud.invalid_end_date":                      "Invalid end date",
		"crud.invalid_today":                         "Invalid today date",
		"crud.fetch_upcoming_events_failed":          "Failed to fetch upcoming events",
		"crud.invalid_status_value":                  "Invalid status value",
		"crud.invalid_from_date_format":              "Invalid 'from' date format (use YYYY-MM-DD)",
		"crud.invalid_to_date_format":                "Invalid 'to' date format (use YYYY-MM-DD)",
		"crud.search_filters_required":               "At least one search filter is required (q, status, from, to, client_id)",
		"crud.search_events_failed":                  "Failed to search events",
		"crud.invalid_event_id":                      "Invalid event ID",
		"crud.event_not_found":                       "Event not found",
		"crud.event_complete_balance_remaining":      "Cannot complete: $%.2f remaining",
		"plan.limit_exceeded":                        "You've reached your plan limit. Upgrade to Pro to continue.",
		"rate_limit.too_many_requests":               "Too many requests in a short time. Please wait a moment and try again.",
		"dashboard.fetch_kpis_failed":                "Failed to get dashboard KPIs",
		"dashboard.invalid_period":                   "Invalid period. Must be 'month', 'quarter', or 'year'",
		"dashboard.fetch_revenue_chart_failed":       "Failed to get revenue chart",
		"dashboard.invalid_scope":                    "Invalid scope. Must be 'month' or 'all'",
		"dashboard.fetch_events_by_status_failed":    "Failed to get events by status",
		"dashboard.fetch_top_clients_failed":         "Failed to get top clients",
		"dashboard.fetch_product_demand_failed":      "Failed to get product demand",
		"dashboard.fetch_forecast_failed":            "Failed to get forecast",
		"dashboard.fetch_summary_failed":             "Failed to get dashboard summary",
		"dashboard.fetch_attention_failed":           "Failed to get attention items",
		"staff.search_failed":                        "Failed to search staff",
		"staff.fetch_failed":                         "Failed to fetch staff",
		"staff.invalid_id":                           "Invalid staff ID",
		"staff.not_found":                            "Staff not found",
		"staff.verify_limits_failed":                 "Failed to verify staff limits",
		"staff.create_failed":                        "Failed to create staff",
		"staff.update_failed":                        "Failed to update staff",
		"staff.availability_date_required":           "date or (start,end) is required",
		"staff.invalid_start_date":                   "invalid start date, expected YYYY-MM-DD",
		"staff.invalid_end_date":                     "invalid end date, expected YYYY-MM-DD",
		"staff.end_before_start":                     "end must be on or after start",
		"staff.fetch_availability_failed":            "Failed to fetch availability",
		"staff.invite_not_configured":                "Invite support is not configured",
		"staff.fetch_user_failed":                    "Failed to fetch user",
		"staff.team_member_plan_required":            "Team member login is available on Pro and Business plans",
		"staff.invalid_target_role":                  "target_role must be one of: team_member, assistant",
		"staff.assistant_plan_required":              "Assistant access is available on Business plan",
		"staff.invite_email_required":                "Staff must have an email before sending an invite",
		"staff.create_invite_token_failed":           "Failed to create invite token",
		"staff.create_invite_failed":                 "Failed to create invite",
		"staff.revoke_invite_failed":                 "Failed to revoke invite",
		"staff.team_member_access_required":          "Team member access required",
		"staff.portal_scope_failed":                  "Could not resolve portal access",
		"staff.portal_no_team_link":                  "You have no linked team",
		"staff.plan_expired":                         "Your plan has expired; renew it to invite collaborators",
		"staff.fetch_assignments_failed":             "Failed to fetch assignments",
		"staff.invalid_assignment_id":                "Invalid assignment ID",
		"staff.invalid_response_value":               "response must be one of: accept, decline",
		"staff.assignment_not_found":                 "Assignment not found",
		"staff.assignment_forbidden":                 "Assignment does not belong to current user",
		"staff.assignment_not_pending":               "Assignment is no longer pending",
		"staff.offer_already_filled":                 "Offer slot already taken",
		"staff.update_assignment_failed":             "Failed to update assignment response",
		"staff.fetch_execution_state_failed":         "Failed to fetch execution state",
		"staff.quick_note_too_long":                  "quick_note is too long",
		"staff.save_execution_state_failed":          "Failed to save execution state",
		"staff.invalid_timeline_limit":               "limit must be an integer between 1 and 200",
		"staff.fetch_timeline_failed":                "Failed to fetch timeline",
		"staff.invalid_timeline_item_id":             "Invalid timeline item ID",
		"staff.mark_timeline_read_failed":            "Failed to mark timeline as read",
	},
}

func NormalizeLocale(locale string) string {
	trimmed := strings.TrimSpace(strings.ToLower(locale))
	if trimmed == "" {
		return DefaultLocale
	}
	base := strings.Split(trimmed, "-")[0]
	if _, ok := catalogs[base]; ok {
		return base
	}
	return DefaultLocale
}

func LocaleFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if locale, ok := ctx.Value(LocaleContextKey).(string); ok {
		return NormalizeLocale(locale)
	}
	return ""
}

func WithLocale(ctx context.Context, locale string) context.Context {
	return context.WithValue(ctx, LocaleContextKey, NormalizeLocale(locale))
}

func LocaleFromRequest(r *http.Request) string {
	if r == nil {
		return NoContextLocale
	}
	locale := LocaleFromContext(r.Context())
	if locale != "" {
		return locale
	}
	header := r.Header.Get("Accept-Language")
	if header == "" {
		return NoContextLocale
	}
	parts := strings.Split(header, ",")
	if len(parts) == 0 {
		return NoContextLocale
	}
	lang := strings.Split(parts[0], ";")[0]
	return NormalizeLocale(lang)
}

func T(locale, key string, args ...any) string {
	normalized := NormalizeLocale(locale)
	if msg, ok := catalogs[normalized][key]; ok {
		if len(args) > 0 {
			return fmt.Sprintf(msg, args...)
		}
		return msg
	}
	if msg, ok := catalogs[DefaultLocale][key]; ok {
		if len(args) > 0 {
			return fmt.Sprintf(msg, args...)
		}
		return msg
	}
	return key
}

func Message(ctx context.Context, key string, args ...any) string {
	locale := LocaleFromContext(ctx)
	if locale == "" {
		locale = NoContextLocale
	}
	return T(locale, key, args...)
}
