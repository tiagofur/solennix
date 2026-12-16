import XCTest
@testable import SolennixCore

final class StarterCatalogTests: XCTestCase {

    private var decoder: JSONDecoder {
        let d = JSONDecoder()
        d.keyDecodingStrategy = .convertFromSnakeCase
        return d
    }

    func testDecodesStarterCatalogsResponse() throws {
        let json = """
        {"currency":"MXN","prices_included":true,"catalogs":[
          {"vertical":"kids_party","label":"Fiestas infantiles","description":"Paquetes",
           "products":[{"name":"Inflable","category":"Juegos","base_price":1800}]},
          {"vertical":"future_vertical","label":"Nuevo","description":"","products":[]}
        ]}
        """.data(using: .utf8)!

        let response = try decoder.decode(StarterCatalogsResponse.self, from: json)

        XCTAssertEqual(response.currency, "MXN")
        XCTAssertTrue(response.pricesIncluded)
        XCTAssertEqual(response.catalogs.count, 2, "unknown verticals must not break decoding")
        XCTAssertEqual(response.catalogs[0].id, StarterVertical.kidsParty.rawValue)
        XCTAssertEqual(response.catalogs[0].products.first?.basePrice, 1800)
    }

    func testDecodesApplyResponseIgnoringProducts() throws {
        let json = #"{"vertical":"catering","products":[{"id":"x","name":"Taquiza"}]}"#.data(using: .utf8)!
        let applied = try decoder.decode(AppliedStarterCatalog.self, from: json)
        XCTAssertEqual(applied.vertical, "catering")
    }

    func testVerticalRawValuesMatchBackend() {
        XCTAssertEqual(StarterVertical.allCases.map(\.rawValue),
                       ["catering", "decoration", "kids_party", "wedding_planner", "general"])
    }
}
