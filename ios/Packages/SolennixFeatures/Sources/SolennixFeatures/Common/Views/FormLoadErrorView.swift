import SwiftUI
import SolennixDesign

/// Replaces an edit form whose record did not load. Showing the empty form instead
/// would let the user save blank values over the stored record.
struct FormLoadErrorView: View {
    let message: String
    let retry: () -> Void

    var body: some View {
        ContentUnavailableView {
            Label(
                FeatureL10n.text("common.form.load_error_title", "No se pudieron cargar los datos"),
                systemImage: "exclamationmark.triangle"
            )
        } description: {
            Text(message)
        } actions: {
            Button(FeatureL10n.text("common.form.load_error_retry", "Reintentar"), action: retry)
                .buttonStyle(.borderedProminent)
                .tint(SolennixColors.primary)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(SolennixColors.surfaceGrouped)
    }
}
