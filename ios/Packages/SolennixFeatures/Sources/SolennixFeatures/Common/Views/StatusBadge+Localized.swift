import SwiftUI
import SolennixCore
import SolennixDesign

extension StatusBadge {
    /// Badge with the status name in the system language.
    init(_ status: EventStatus) {
        let label = switch status {
        case .quoted: CalendarStrings.statusQuoted
        case .confirmed: CalendarStrings.statusConfirmed
        case .completed: CalendarStrings.statusCompleted
        case .cancelled: CalendarStrings.statusCancelled
        }
        self.init(status: status.rawValue, label: label)
    }
}
