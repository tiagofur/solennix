import SwiftUI
import SolennixDesign

/// A label with its amount on the right. When both do not fit on one line the
/// amount goes below, whole: "$44,000.00" must never break into "$44,000.0 / 0".
struct AdaptiveValueRow<LabelContent: View, ValueContent: View>: View {
    @ViewBuilder let label: LabelContent
    @ViewBuilder let value: ValueContent

    var body: some View {
        ViewThatFits(in: .horizontal) {
            HStack(spacing: Spacing.sm) {
                label
                Spacer(minLength: 0)
                value.lineLimit(1)
            }

            VStack(alignment: .leading, spacing: Spacing.xxs) {
                label
                    .frame(maxWidth: .infinity, alignment: .leading)
                value
                    .lineLimit(1)
                    .minimumScaleFactor(0.5)
                    .frame(maxWidth: .infinity, alignment: .trailing)
            }
        }
    }
}
