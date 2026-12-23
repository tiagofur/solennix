import SwiftUI
import SolennixCore

/// How much an entered payment exceeds the event's balance.
enum Overpayment {
    /// `nil` when the amount fits in the balance or is not a valid number.
    static func excess(amount: String, balance: Double) -> Double? {
        guard let parsed = DecimalInput.parse(amount) else { return nil }
        let excess = EventFinancials.round2(EventFinancials.round2(parsed) - EventFinancials.round2(balance))
        return excess > 0 ? excess : nil
    }
}

extension View {
    /// Asks before saving a payment larger than the balance. It only warns: an
    /// extra payment can be intended (a tip, a change to be added later).
    func overpaymentConfirmation(
        isPresented: Binding<Bool>,
        amount: String,
        balance: Double,
        currency: String?,
        onConfirm: @escaping () -> Void
    ) -> some View {
        alert(CommonStrings.overpaymentTitle, isPresented: isPresented) {
            Button(CommonStrings.overpaymentConfirm, action: onConfirm)
            Button(CommonStrings.overpaymentCorrect, role: .cancel) {}
        } message: {
            Text(CommonStrings.overpaymentMessage(
                balance: balance.formattedCurrency(code: currency),
                excess: (Overpayment.excess(amount: amount, balance: balance) ?? 0).formattedCurrency(code: currency)
            ))
        }
    }
}
