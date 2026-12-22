import XCTest

// MARK: - L10n Catalog Coverage Guard (B-4, U1)
//
// Permanent invariant: every SYMBOLIC (dot-separated namespace identifier,
// e.g. `settings.profile.language`) catalog key across the SolennixFeatures,
// App and Widget catalogs MUST ship BOTH `en` and `es`.
// "Present" = a translated `stringUnit.value` OR a complete
// `variations.plural.{one,other}` set (mirrors the B-3 plural mechanism).
//
// Why symbolic-only: the catalogs also carry hundreds of orphan/stale
// prose-string residue (empty `{}` entries inherited from pre-B-2
// `Text("Spanish literal")` calls). Those are B-5 cleanup territory and are
// deliberately excluded, so this guard passes green today (0 gap) and protects
// only the keys that actually ship.
//
// Second invariant: every key passed to `FeatureL10n` (or its `tr`/`trf`
// wrappers) in the SolennixFeatures sources MUST exist in the Features catalog;
// otherwise English devices silently show the Spanish default.
//
// The `InfoPlist.xcstrings` catalog (app metadata) is intentionally NOT
// covered — it carries permission descriptions, not UI strings.
//
// RED -> GREEN:
//   * `testCoverageLogic_ReportsGapWhenLocaleMissing` proves the evaluator
//     reports a gap the instant a symbolic key loses its `es` (the RED
//     simulation that would fail the guard).
//   * `testCatalog_*_everySymbolicKeyHasEnAndEs` are GREEN today (B-1/B-2/B-3
//     completed the catalog), so the guard is a future-drift tripwire.

final class L10nCatalogCoverageTests: XCTestCase {

    // Catalog sources, expressed relative to the `ios/` directory.
    private static let featuresCatalogPath = "Packages/SolennixFeatures/Sources/SolennixFeatures/Resources/Localizable.xcstrings"
    private static let appCatalogPath = "Solennix/Localizable.xcstrings"
    private static let widgetCatalogPath = "SolennixWidgetExtension/Localizable.xcstrings"

    /// The `ios/` directory, derived from this source file's compile-time path.
    /// The catalog `.xcstrings` are read as SOURCE JSON (not compiled
    /// `.strings`) because plural `variations.plural.{one,other}` keys compile
    /// into `.stringsdict`, which a flat `.strings` lookup cannot see.
    private static var iosRoot: URL {
        URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent()   // .../SolennixTests/
            .deletingLastPathComponent()   // .../ios/
    }

    private static func catalogURL(_ relative: String) -> URL {
        iosRoot.appendingPathComponent(relative)
    }

    // MARK: - Pure coverage logic (unit-tested, no I/O)

    /// A "symbolic" key is a dot-separated namespace identifier such as
    /// `settings.profile.language`. Orphan prose keys that merely *contain* a
    /// period — trailing-sentence dots ("Cargando..."), decimals ("0.00"),
    /// format strings ("%@ est.") — are NOT symbolic and are excluded (B-5
    /// cleanup territory). With this definition the merged B-1/B-2/B-3
    /// catalogs carry 0 en/es gaps (1577 symbolic keys in Features).
    private static let symbolicKeyPattern: NSRegularExpression = {
        // first segment starts with a letter; segments are [A-Za-z0-9_]+; >= 2 segments
        let pattern = "^[A-Za-z][A-Za-z0-9_]*(\\.[A-Za-z0-9_]+)+$"
        return try! NSRegularExpression(pattern: pattern)
    }()

    private static func isSymbolic(_ key: String) -> Bool {
        let range = NSRange(key.startIndex..., in: key)
        return symbolicKeyPattern.firstMatch(in: key, range: range) != nil
    }

    /// The set of (key, locale) gaps in `strings`. Each SYMBOLIC key must carry
    /// BOTH `en` and `es`, each "present" per `isPresent`.
    static func coverageGaps(_ strings: [String: Any]) -> [(key: String, locale: String)] {
        var gaps: [(key: String, locale: String)] = []
        for (key, rawEntry) in strings {
            guard isSymbolic(key) else { continue }                    // symbolic only
            guard let entry = rawEntry as? [String: Any] else { continue }
            let localizations = (entry["localizations"] as? [String: Any]) ?? [:]
            for locale in ["en", "es"] where !isPresent(localizations[locale]) {
                gaps.append((key, locale))
            }
        }
        return gaps
    }

    /// "Present" = a translated, non-empty `stringUnit.value` OR a complete
    /// `variations.plural.{one,other}` set (both variations translated).
    private static func isPresent(_ raw: Any?) -> Bool {
        guard let loc = raw as? [String: Any] else { return false }
        if let unit = loc["stringUnit"] as? [String: Any],
           (unit["state"] as? String) == "translated",
           let value = unit["value"] as? String, !value.isEmpty {
            return true
        }
        if let variations = loc["variations"] as? [String: Any],
           let plural = variations["plural"] as? [String: Any],
           let one = plural["one"] as? [String: Any],
           let other = plural["other"] as? [String: Any],
           isUnitTranslated(one), isUnitTranslated(other) {
            return true
        }
        return false
    }

    private static func isUnitTranslated(_ dict: [String: Any]) -> Bool {
        guard let unit = dict["stringUnit"] as? [String: Any] else { return false }
        return (unit["state"] as? String) == "translated"
            && !(unit["value"] as? String ?? "").isEmpty
    }

    // MARK: - Pure-logic tests (RED -> GREEN proof)

    func testCoverageLogic_ReportsGapWhenLocaleMissing() {
        // Complete bilingual string key -> 0 gaps.
        let complete: [String: Any] = [
            "complete.string": [
                "localizations": [
                    "en": ["stringUnit": ["state": "translated", "value": "Search"]],
                    "es": ["stringUnit": ["state": "translated", "value": "Buscar"]],
                ] as [String: Any],
            ] as [String: Any],
        ]
        XCTAssertTrue(Self.coverageGaps(complete).isEmpty,
                      "a complete bilingual symbolic key must report 0 gaps")

        // RED: same key with its `es` removed -> exactly one (key, es) gap.
        let missingEs: [String: Any] = [
            "complete.string": [
                "localizations": [
                    "en": ["stringUnit": ["state": "translated", "value": "Search"]],
                ] as [String: Any],
            ] as [String: Any],
        ]
        let gaps = Self.coverageGaps(missingEs)
        XCTAssertEqual(gaps.count, 1)
        XCTAssertEqual(gaps.first?.key, "complete.string")
        XCTAssertEqual(gaps.first?.locale, "es")
    }

    func testCoverageLogic_PluralKeyCountsAsPresent() {
        let strings: [String: Any] = [
            "plural.only": [
                "localizations": [
                    "en": ["variations": ["plural": [
                        "one": ["stringUnit": ["state": "translated", "value": "%lld event"]],
                        "other": ["stringUnit": ["state": "translated", "value": "%lld events"]],
                    ] as [String: Any]]] as [String: Any],
                    "es": ["variations": ["plural": [
                        "one": ["stringUnit": ["state": "translated", "value": "%lld evento"]],
                        "other": ["stringUnit": ["state": "translated", "value": "%lld eventos"]],
                    ] as [String: Any]]] as [String: Any],
                ] as [String: Any],
            ] as [String: Any],
        ]
        XCTAssertTrue(Self.coverageGaps(strings).isEmpty,
                      "a plural key with one+other for both locales must be present")
    }

    func testCoverageLogic_PluralKeyMissingVariationIsAGap() {
        let strings: [String: Any] = [
            "plural.incomplete": [
                "localizations": [
                    "en": ["variations": ["plural": [
                        "one": ["stringUnit": ["state": "translated", "value": "%lld event"]],
                        // "other" missing -> not present -> gap
                    ] as [String: Any]]] as [String: Any],
                    "es": ["variations": ["plural": [
                        "one": ["stringUnit": ["state": "translated", "value": "%lld evento"]],
                        "other": ["stringUnit": ["state": "translated", "value": "%lld eventos"]],
                    ] as [String: Any]]] as [String: Any],
                ] as [String: Any],
            ] as [String: Any],
        ]
        let gaps = Self.coverageGaps(strings)
        XCTAssertTrue(gaps.contains { $0.key == "plural.incomplete" && $0.locale == "en" })
    }

    func testCoverageLogic_NonSymbolicAndEmptyKeysAreExcluded() {
        // Orphan prose keys (no dot), the empty "" key, AND prose/decimal keys
        // that merely contain a period (B-5 cleanup territory) are out of
        // scope, so they never produce a gap even when empty.
        let strings: [String: Any] = [
            "Buscar": [:] as [String: Any],
            "": [:] as [String: Any],
            "Cargando...": [:] as [String: Any],     // trailing-sentence period, not symbolic
            "0.00": [:] as [String: Any],            // decimal, not symbolic
            "%@ est.": [:] as [String: Any],         // format string with period, not symbolic
            "ok.symbolic": [
                "localizations": [
                    "en": ["stringUnit": ["state": "translated", "value": "OK"]],
                    "es": ["stringUnit": ["state": "translated", "value": "OK"]],
                ] as [String: Any],
            ] as [String: Any],
        ]
        XCTAssertTrue(Self.coverageGaps(strings).isEmpty)
    }

    // MARK: - Real-catalog sweep (GREEN today)

    private static func loadStrings(_ relative: String,
                                    file: StaticString = #file, line: UInt = #line) throws -> [String: Any] {
        let url = catalogURL(relative)
        guard let data = try? Data(contentsOf: url) else {
            throw NSError(domain: "L10nCatalogCoverageTests", code: 1, userInfo: [
                NSLocalizedDescriptionKey: "catalog not found at \(url.path) — run from the source tree",
            ])
        }
        let json = try JSONSerialization.jsonObject(with: data, options: [])
        guard let root = json as? [String: Any],
              let strings = root["strings"] as? [String: Any] else {
            XCTFail("catalog \(relative) is not valid .xcstrings JSON", file: file, line: line)
            return [:]
        }
        return strings
    }

    func testCatalog_features_everySymbolicKeyHasEnAndEs() throws {
        let strings = try Self.loadStrings(Self.featuresCatalogPath)
        let gaps = Self.coverageGaps(strings)
        XCTAssertTrue(gaps.isEmpty, "Features catalog symbolic keys missing en/es:\n" + format(gaps))
    }

    func testCatalog_app_everySymbolicKeyHasEnAndEs() throws {
        let strings = try Self.loadStrings(Self.appCatalogPath)
        let gaps = Self.coverageGaps(strings)
        XCTAssertTrue(gaps.isEmpty, "App catalog symbolic keys missing en/es:\n" + format(gaps))
    }

    func testCatalog_widget_everySymbolicKeyHasEnAndEs() throws {
        let strings = try Self.loadStrings(Self.widgetCatalogPath)
        let gaps = Self.coverageGaps(strings)
        XCTAssertTrue(gaps.isEmpty, "Widget catalog symbolic keys missing en/es:\n" + format(gaps))
    }

    // MARK: - Source sweep: every key used in code exists in the catalog

    /// `FeatureL10n.text("key", "Spanish default")` and its wrappers fall back
    /// to the Swift default when the key is absent, so a missing key is silent:
    /// English devices simply show Spanish. This sweep turns that into a failure.
    func testFeaturesSource_everyUsedKeyExistsInCatalog() throws {
        let catalog = try Self.loadStrings(Self.featuresCatalogPath)
        let sources = try Self.featuresSwiftSources()
        XCTAssertGreaterThan(sources.count, 100, "Features sources not found — run from the source tree")

        var used = 0
        var problems: [String] = []
        for source in sources {
            let usage = Self.keyUsage(in: source.text)
            used += usage.keys.count
            problems += usage.keys.filter { catalog[$0] == nil }
                .map { "  - \($0) [\(source.name): not in catalog]" }
            problems += usage.unverifiable
                .filter { !Self.enumeratedDynamicKeys.contains($0) }
                .map { "  - \($0) [\(source.name): key built at runtime, cannot be verified]" }
            problems += usage.interpolatedDefaults
                .map { "  - \($0) [\(source.name): default uses \\(...); use FeatureL10n.format with %@/%lld]" }
        }
        XCTAssertGreaterThan(used, 1500, "key scan found suspiciously few keys — helper names changed?")
        XCTAssertTrue(problems.isEmpty,
                      "Features code uses keys the catalog cannot resolve:\n" + problems.sorted().joined(separator: "\n"))
    }

    /// Runtime-built keys whose full set is covered by
    /// `testContractVariables_everyDynamicKeyExistsInCatalog`.
    private static let enumeratedDynamicKeys: Set<String> = [
        #"settings.contract.category.\(category.lowercased())"#,
        #"settings.contract.variable.\(variable.id)"#,
    ]

    func testContractVariables_everyDynamicKeyExistsInCatalog() throws {
        let catalog = try Self.loadStrings(Self.featuresCatalogPath)
        let source = try XCTUnwrap(Self.featuresSwiftSources().first { $0.name == "ContractDefaultsView.swift" }).text
        let entries = Self.captures(#"ContractVariable\(id: "([^"]+)", label: "[^"]+", category: "([^"]+)""#, in: source)
        XCTAssertFalse(entries.isEmpty, "ContractVariable declarations not found")
        let keys = Set(entries.flatMap {
            ["settings.contract.variable.\($0[0])", "settings.contract.category.\($0[1].lowercased())"]
        })
        XCTAssertEqual(keys.filter { catalog[$0] == nil }.sorted(), [])
    }

    func testKeyScan_findsEveryCallShape() {
        let source = #"""
        // tr("in.comment", "No")
        private func tr(_ key: String, _ value: String) -> String { FeatureL10n.text(key, value) }
        let a = tr("plain.key", "Hola")
        let b = FeatureL10n.format(
            "multi.line",
            "Hola %@", name
        )
        let c = tr(one ? "ternary.one" : "ternary.other", "x")
        let stateKey: String
        stateKey = "via.variable"
        let otherKey = n == 1 ? "via.var_one" : "via.var_other"
        let d = tr(stateKey, fallback) + FeatureL10n.plural(otherKey, fallback, count: n)
        let e = tr("dynamic.\(id)", "x")
        let f = tr("bad.default", "Día \(day)")
        let h = Self.tr("static.call", "Hola")
        let g = trf("good.format", "Se eliminará a \(name)", name)
        Image(systemName: "calendar.badge.plus")
        """#
        let usage = Self.keyUsage(in: source)
        XCTAssertEqual(usage.keys, ["plain.key", "multi.line", "ternary.one", "ternary.other", "via.variable",
                                    "via.var_one", "via.var_other", "bad.default", "good.format", "static.call"])
        XCTAssertEqual(usage.unverifiable, [#"dynamic.\(id)"#])
        XCTAssertEqual(usage.interpolatedDefaults, ["bad.default"])
    }

    private struct KeyUsage {
        var keys: Set<String> = []
        var unverifiable: Set<String> = []
        var interpolatedDefaults: Set<String> = []
    }

    private static let literalPattern = #""((?:[^"\\]|\\.)*)""#

    /// Extracts the keys passed to the localization helpers: string literals in
    /// the first argument (including ternaries), and literals assigned in the
    /// same file to a variable passed as the first argument.
    private static func keyUsage(in rawSource: String) -> KeyUsage {
        let source = rawSource.replacingOccurrences(of: #"(?m)^\s*//.*$"#, with: "", options: .regularExpression)
        let helper = #"(?<!\w)(?<!func )(tr|trf|trf2|teamPortalTr|FeatureL10n\.(?:text|format|plural))\(\s*"#
        var usage = KeyUsage()

        func record(_ literals: [String]) {
            for literal in literals {
                if literal.contains(#"\("#) {
                    usage.unverifiable.insert(literal)
                } else if isSymbolic(literal) {
                    usage.keys.insert(literal)
                }
            }
        }

        // First argument with at least one literal: everything up to the comma
        // that follows a literal (keys never contain commas).
        for call in captures(helper + #"((?:[^",(){}]*"# + literalPattern + #")+)\s*,\s*(?:"# + literalPattern + ")?", in: source) {
            let literals = captures(literalPattern, in: call[1]).map { $0[0] }
            record(literals)
            // `trf*` pass their arguments separately, so an interpolated
            // default there only affects the fallback, not the template.
            if !call[0].hasPrefix("trf"), call[3].contains(#"\("#) {
                usage.interpolatedDefaults.formUnion(literals.filter(isSymbolic))
            }
        }

        let variables = Set(captures(helper + #"([A-Za-z_]\w*)\s*,"#, in: source).map { $0[1] })
        for variable in variables {
            let assignment = #"(?<![\w.])"# + variable + #"(?:\s*:\s*String)?\s*=(?!=)([^\n]*)"#
            for match in captures(assignment, in: source) {
                record(captures(literalPattern, in: match[0]).map { $0[0] })
            }
        }
        // Keys stored in a table, e.g. `Option(key:labelKey:defaultLabel:icon:)`.
        record(captures(#"\blabelKey:\s*"# + literalPattern, in: source).map { $0[0] })
        return usage
    }

    /// Capture groups (1...) of every match; unmatched optional groups are "".
    private static func captures(_ pattern: String, in text: String) -> [[String]] {
        let regex = try! NSRegularExpression(pattern: pattern)
        return regex.matches(in: text, range: NSRange(text.startIndex..., in: text)).map { match in
            (1..<match.numberOfRanges).map { index in
                Range(match.range(at: index), in: text).map { String(text[$0]) } ?? ""
            }
        }
    }

    private static func featuresSwiftSources() throws -> [(name: String, text: String)] {
        let root = iosRoot.appendingPathComponent("Packages/SolennixFeatures/Sources/SolennixFeatures")
        let files = FileManager.default.enumerator(at: root, includingPropertiesForKeys: nil)?
            .compactMap { $0 as? URL }
            .filter { $0.pathExtension == "swift" } ?? []
        return try files.map { ($0.lastPathComponent, try String(contentsOf: $0, encoding: .utf8)) }
    }

    /// RED proof on the REAL App catalog: demonstrates the guard would FAIL if
    /// a shipped symbolic key lost its `es` translation (catches future drift).
    func testCatalog_redProof_deliberatelyRemovedSpanishIsCaught() throws {
        var strings = try Self.loadStrings(Self.appCatalogPath)
        guard let probeKey = strings.keys.first(where: { Self.isSymbolic($0) }),
              let probeEntry = strings[probeKey] as? [String: Any] else {
            throw XCTSkip("app catalog has no symbolic key to probe")
        }
        strings[probeKey] = Self.entryByRemoving(locale: "es", from: probeEntry)
        let gaps = Self.coverageGaps(strings)
        XCTAssertTrue(gaps.contains { $0.key == probeKey && $0.locale == "es" },
                      "removing es from \(probeKey) must be reported as a gap")
    }

    // MARK: - Helpers

    private static func entryByRemoving(locale: String, from entry: [String: Any]) -> [String: Any] {
        var copy = entry
        var localizations = (copy["localizations"] as? [String: Any]) ?? [:]
        localizations.removeValue(forKey: locale)
        copy["localizations"] = localizations
        return copy
    }

    private func format(_ gaps: [(key: String, locale: String)]) -> String {
        gaps.map { "  - \($0.key) [missing \($0.locale)]" }.joined(separator: "\n")
    }
}
