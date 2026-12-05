import UIKit

/// Tracks an active touch/pointer selection drag so release and cancellation
/// never move Ghostty's pointer to `(0, 0)` when UIKit reports zero touches,
/// and so a cancelled gesture drops the aborted selection instead of keeping it.
struct SelectionGestureState {
    enum Action: Equatable {
        case ignore
        case begin(CGPoint, shift: Bool)
        case move(CGPoint, shift: Bool)
        case end(fallback: CGPoint, shift: Bool)
        case cancel(shift: Bool)
    }

    private(set) var active = false
    private(set) var lastPoint: CGPoint = .zero
    private(set) var shift = false

    mutating func update(
        state: UIGestureRecognizer.State,
        touches: Int,
        location: CGPoint,
        requireSingleTouch: Bool,
        mouseCaptured: Bool
    ) -> Action {
        switch state {
        case .began:
            guard touches > 0 else { return .ignore }
            active = true
            lastPoint = location
            shift = mouseCaptured
            return .begin(location, shift: shift)
        case .changed:
            guard active else { return .ignore }
            if requireSingleTouch ? (touches != 1) : (touches == 0) {
                return .ignore
            }
            lastPoint = location
            return .move(location, shift: shift)
        case .ended:
            guard active else { return .ignore }
            active = false
            let p = touches > 0 ? location : lastPoint
            return .end(fallback: p, shift: shift)
        default:
            guard active else { return .ignore }
            active = false
            return .cancel(shift: shift)
        }
    }

    mutating func reset() {
        active = false
    }
}
