import SwiftUI

/// Small inline banner indicating data is from cache, not fresh from API.
public struct CachedDataBanner: View {

    private let text: String

    public init(text: String = "Mostrando datos guardados") {
        self.text = text
    }

    public var body: some View {
        HStack(spacing: Spacing.xs) {
            Image(systemName: "clock.arrow.circlepath")
                .font(.caption2)
            Text(text)
                .font(.caption2)
        }
        .foregroundStyle(SolennixColors.warning)
        .padding(.vertical, Spacing.xs)
        .frame(maxWidth: .infinity)
        .background(SolennixColors.warningBg, ignoresSafeAreaEdges: [])
    }
}
