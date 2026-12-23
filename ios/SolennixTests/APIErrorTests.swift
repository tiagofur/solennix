import XCTest
import Foundation
@testable import SolennixCore

final class APIErrorTests: XCTestCase {

    func testErrorDescriptionForCoreCases() {
        XCTAssertEqual(APIError.unauthorized.errorDescription, "Tu sesión ha expirado. Por favor inicia sesión de nuevo.")
        XCTAssertEqual(APIError.networkError("timeout").errorDescription, "timeout")
        XCTAssertEqual(APIError.serverError(statusCode: 500, message: "boom").errorDescription, "Error del servidor. Intenta más tarde.")
        XCTAssertEqual(APIError.decodingError.errorDescription, "Error al procesar la respuesta del servidor.")
        XCTAssertEqual(APIError.unknown.errorDescription, "Ocurrió un error desconocido.")
        XCTAssertEqual(APIError.accountBlocked(unlockRequestToken: nil).errorDescription, "Tu cuenta fue suspendida. Contacta a soporte para más información.")
        XCTAssertEqual(APIError.accountDeleted.errorDescription, "Esta cuenta fue eliminada y ya no está disponible.")
        XCTAssertEqual(APIError.queuedOffline.errorDescription, APIError.queuedOfflineUserMessage)
    }

    func testEventCompletionBlockedUsesBackendMessage() {
        let error = APIError.eventCompletionBlocked(
            message: "No se puede completar: quedan $1500.00 por cobrar",
            remaining: 1500,
            currency: "MXN"
        )

        XCTAssertEqual(error.errorDescription, "No se puede completar: quedan $1500.00 por cobrar")
        XCTAssertEqual(error.userFacingMessage, "No se puede completar: quedan $1500.00 por cobrar")
    }

    func testPlanLimitExceededUsesBackendMessage() {
        let error = APIError.planLimitExceeded(
            message: "Límite alcanzado",
            limitType: "products",
            current: 10,
            max: 10
        )

        XCTAssertEqual(error.errorDescription, "Límite alcanzado")
        XCTAssertEqual(error.userFacingMessage, "Límite alcanzado")
    }

    func testUserFacingMessageForAPIErrorCases() {
        XCTAssertEqual(APIError.unauthorized.userFacingMessage, "Sesión expirada. Inicia sesión de nuevo.")
        XCTAssertEqual(APIError.networkError("x").userFacingMessage, "Ocurrió un error de conexión. Intenta de nuevo.")
        XCTAssertEqual(APIError.decodingError.userFacingMessage, "Error al procesar la respuesta del servidor.")
        XCTAssertEqual(APIError.unknown.userFacingMessage, "Ocurrió un error inesperado. Intenta de nuevo.")
        XCTAssertEqual(APIError.accountBlocked(unlockRequestToken: nil).userFacingMessage, "Tu cuenta fue suspendida. Contacta a soporte para más información.")
        XCTAssertEqual(APIError.accountDeleted.userFacingMessage, "Esta cuenta fue eliminada y ya no está disponible.")
        XCTAssertEqual(APIError.queuedOffline.userFacingMessage, APIError.queuedOfflineUserMessage)
    }

    func testUserFacingMessageForStatusCodeUsesExpectedMappings() {
        XCTAssertEqual(APIError.userFacingMessage(forStatusCode: 401), "Sesión expirada. Inicia sesión de nuevo.")
        XCTAssertEqual(APIError.userFacingMessage(forStatusCode: 403), "No tienes permisos para esta acción.")
        XCTAssertEqual(APIError.userFacingMessage(forStatusCode: 404), "No se encontró el recurso solicitado.")
        XCTAssertEqual(APIError.userFacingMessage(forStatusCode: 429), "Demasiadas solicitudes. Espera un momento e intenta de nuevo.")
        XCTAssertEqual(APIError.userFacingMessage(forStatusCode: 503), "Error del servidor. Intenta más tarde.")
        XCTAssertEqual(APIError.userFacingMessage(forStatusCode: 499, serverMessage: "detalle"), "detalle")
    }

    func testUserFacingMessageForStatusCodeUsesFallbacksWhenNeeded() {
        XCTAssertEqual(APIError.userFacingMessage(forStatusCode: 409), "Conflicto con los datos actuales. Intenta de nuevo.")
        XCTAssertEqual(APIError.userFacingMessage(forStatusCode: 422), "Los datos enviados no son válidos.")
        XCTAssertEqual(APIError.userFacingMessage(forStatusCode: 418), "Error en la solicitud. Intenta de nuevo.")
        XCTAssertEqual(APIError.userFacingMessage(forStatusCode: 302), "Ocurrió un error inesperado. Intenta de nuevo.")
    }

    func testUserFacingMessageForURLErrorMappings() {
        XCTAssertEqual(APIError.userFacingMessage(for: URLError(.timedOut)), "La conexión tardó demasiado. Intenta de nuevo.")
        XCTAssertEqual(APIError.userFacingMessage(for: URLError(.notConnectedToInternet)), "Sin conexión a internet.")
        XCTAssertEqual(APIError.userFacingMessage(for: URLError(.networkConnectionLost)), "Se perdió la conexión. Intenta de nuevo.")
        XCTAssertEqual(APIError.userFacingMessage(for: URLError(.cannotConnectToHost)), "No se pudo conectar al servidor. Verifica tu conexión.")
        XCTAssertEqual(APIError.userFacingMessage(for: URLError(.secureConnectionFailed)), "Error de seguridad en la conexión. Intenta de nuevo.")
        XCTAssertEqual(APIError.userFacingMessage(for: URLError(.badURL)), "Error de conexión. Intenta de nuevo.")
    }

    func testServerErrorUserFacingUsesStatusMapping() {
        let error = APIError.serverError(statusCode: 422, message: "Campo inválido")
        XCTAssertEqual(error.userFacingMessage, "Campo inválido")
    }

    func testServerMessage_HidesUntranslatedEnglishFromSpanishUsers() {
        XCTAssertNil(APIError.presentable("Invalid request body", language: "es"))
        XCTAssertNil(APIError.presentable("", language: "es"))
        XCTAssertEqual(APIError.presentable("El correo ya está registrado", language: "es"), "El correo ya está registrado")
        XCTAssertEqual(APIError.presentable("Invalid request body", language: "en"), "Invalid request body")
    }
}
