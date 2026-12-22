import XCTest
@testable import SolennixFeatures

final class EventContractTemplateTests: XCTestCase {

    /// The template is a plain literal: a `tr(...)` call inside it is not
    /// evaluated and would be shown verbatim to the client.
    @MainActor
    func testDefaultTemplateContainsNoSourceCode() {
        let template = EventContractPreviewView.defaultTemplate
        XCTAssertFalse(template.contains("tr("))
        XCTAssertFalse(template.contains("events.contract"))
        XCTAssertTrue(template.contains("en lo sucesivo EL PROVEEDOR, y por otra parte [Nombre del cliente], en lo sucesivo EL CLIENTE."))
    }
}
