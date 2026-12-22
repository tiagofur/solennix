import SwiftUI

/// Numeric field that updates its value on every keystroke and shows a
/// placeholder, not a typed "0", when the value is zero.
///
/// `TextField(value:format:)` renders zero as real text, so typing 3500 on top
/// of it saved 35000 and a 10 % discount became 0.0010 %.
struct DecimalField: View {

    let placeholder: String
    @Binding var value: Double
    var maxFractionDigits = 2

    @State private var text = ""
    @FocusState private var isFocused: Bool

    init(_ placeholder: String, value: Binding<Double>, maxFractionDigits: Int = 2) {
        self.placeholder = placeholder
        self._value = value
        self.maxFractionDigits = maxFractionDigits
    }

    var body: some View {
        TextField(placeholder, text: $text)
            .keyboardType(.decimalPad)
            .focused($isFocused)
            .onAppear { hydrate() }
            .onChange(of: text) { _, newText in
                if newText.isEmpty {
                    value = 0
                } else if let parsed = DecimalInput.parse(newText) {
                    value = parsed
                }
            }
            .onChange(of: value) { _, newValue in
                if (DecimalInput.parse(text) ?? 0) != newValue { hydrate() }
            }
            .onChange(of: isFocused) { _, focused in
                if !focused { hydrate() }
            }
    }

    private func hydrate() {
        text = DecimalInput.text(value, maxFractionDigits: maxFractionDigits)
    }
}
