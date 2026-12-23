import Foundation
import NaturalLanguage

/// Represents errors that can occur during API communication.
public enum APIError: LocalizedError, Sendable {
    case unauthorized
    case networkError(String)
    case serverError(statusCode: Int, message: String)
    case decodingError
    case unknown
    /// Thrown when the backend returns 403 `{ error: "plan_limit_exceeded" }`.
    /// Carries the structured limit info so the UI can show a paywall.
    case planLimitExceeded(message: String, limitType: String, current: Int, max: Int)
    /// Thrown when the backend returns 403 `{ code: "account_blocked" }`. A blocked
    /// sign-in also carries a short-lived token to ask for an account review (#367).
    case accountBlocked(unlockRequestToken: String?)
    /// Thrown when the backend returns 403 `{ code: "auth.account_deleted" }`.
    case accountDeleted
    /// Thrown when the backend returns 400 `{ error: "event.completion_blocked" }`.
    case eventCompletionBlocked(message: String, remaining: Double, currency: String)
    /// Mutation accepted into the offline queue; will be sent on reconnect.
    /// Prefer this typed signal over parsing localized `networkError` copy.
    case queuedOffline

    /// Canonical Spanish copy for offline-queue acceptance toasts.
    public static let queuedOfflineUserMessage =
        "Sin conexión: guardamos tu cambio y se enviará automáticamente al reconectarte."

    public var errorDescription: String? {
        switch self {
        case .unauthorized:
            return "Tu sesión ha expirado. Por favor inicia sesión de nuevo."
        case .networkError(let message):
            return message
        case .serverError(let statusCode, let message):
            return Self.userFacingMessage(forStatusCode: statusCode, serverMessage: message)
        case .decodingError:
            return "Error al procesar la respuesta del servidor."
        case .unknown:
            return "Ocurrió un error desconocido."
        case .planLimitExceeded(let message, _, _, _):
            return message
        case .accountBlocked:
            return "Tu cuenta fue suspendida. Contacta a soporte para más información."
        case .accountDeleted:
            return "Esta cuenta fue eliminada y ya no está disponible."
        case .eventCompletionBlocked(let message, _, _):
            return message
        case .queuedOffline:
            return Self.queuedOfflineUserMessage
        }
    }

    /// User-friendly message suitable for display in toasts/alerts.
    /// Maps technical error details to actionable Spanish messages.
    public var userFacingMessage: String {
        switch self {
        case .unauthorized:
            return "Sesión expirada. Inicia sesión de nuevo."
        case .networkError:
            return "Ocurrió un error de conexión. Intenta de nuevo."
        case .serverError(let statusCode, let message):
            return Self.userFacingMessage(forStatusCode: statusCode, serverMessage: message)
        case .decodingError:
            return "Error al procesar la respuesta del servidor."
        case .unknown:
            return "Ocurrió un error inesperado. Intenta de nuevo."
        case .planLimitExceeded(let message, _, _, _):
            return message
        case .accountBlocked:
            return "Tu cuenta fue suspendida. Contacta a soporte para más información."
        case .accountDeleted:
            return "Esta cuenta fue eliminada y ya no está disponible."
        case .eventCompletionBlocked(let message, _, _):
            return message
        case .queuedOffline:
            return Self.queuedOfflineUserMessage
        }
    }

    // MARK: - User-Facing Message Helpers

    /// Maps a URLError to a user-friendly Spanish message.
    public static func userFacingMessage(for urlError: URLError) -> String {
        switch urlError.code {
        case .timedOut:
            return "La conexión tardó demasiado. Intenta de nuevo."
        case .notConnectedToInternet:
            return "Sin conexión a internet."
        case .networkConnectionLost:
            return "Se perdió la conexión. Intenta de nuevo."
        case .cannotFindHost, .cannotConnectToHost, .dnsLookupFailed:
            return "No se pudo conectar al servidor. Verifica tu conexión."
        case .secureConnectionFailed, .serverCertificateUntrusted:
            return "Error de seguridad en la conexión. Intenta de nuevo."
        default:
            return "Error de conexión. Intenta de nuevo."
        }
    }

    /// Maps an HTTP status code to a user-friendly Spanish message.
    /// If the server provided a specific message, it is used for 4xx client errors.
    public static func userFacingMessage(forStatusCode statusCode: Int, serverMessage: String? = nil) -> String {
        let serverMessage = presentable(serverMessage)
        switch statusCode {
        case 401:
            return "Sesión expirada. Inicia sesión de nuevo."
        case 403:
            return "No tienes permisos para esta acción."
        case 404:
            return "No se encontró el recurso solicitado."
        case 409:
            return serverMessage ?? "Conflicto con los datos actuales. Intenta de nuevo."
        case 422:
            return serverMessage ?? "Los datos enviados no son válidos."
        case 429:
            return "Demasiadas solicitudes. Espera un momento e intenta de nuevo."
        case 400...499:
            return serverMessage ?? "Error en la solicitud. Intenta de nuevo."
        case 500...599:
            return "Error del servidor. Intenta más tarde."
        default:
            return "Ocurrió un error inesperado. Intenta de nuevo."
        }
    }

    /// The server message, unless it is empty or an untranslated English text that
    /// would mean nothing to a Spanish-speaking user.
    static func presentable(
        _ message: String?,
        language: String = Bundle.main.preferredLocalizations.first ?? "es"
    ) -> String? {
        guard let message = message?.trimmingCharacters(in: .whitespacesAndNewlines), !message.isEmpty else { return nil }
        guard !language.hasPrefix("en") else { return message }
        let recognizer = NLLanguageRecognizer()
        recognizer.languageConstraints = [.english, .spanish]
        recognizer.processString(message)
        return recognizer.dominantLanguage == .english ? nil : message
    }
}
