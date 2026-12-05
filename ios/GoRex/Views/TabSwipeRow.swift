import SwiftUI
import UIKit

/// Pure swipe-threshold geometry for `TabSwipeRow`, separated for unit testing.
enum TabSwipeGeometry {
    static let buttonSize: CGFloat = 36
    static let buttonSpacing: CGFloat = 8
    static let leadingGap: CGFloat = 8
    static let trailingPadding: CGFloat = 4
    static let revealedWidth: CGFloat = leadingGap + buttonSize * 2 + buttonSpacing + trailingPadding
    static let openThreshold: CGFloat = 48
    static let fullSwipeFraction: CGFloat = 0.55
    static let fastFullSwipeFraction: CGFloat = 0.45
    /// Brief window after a horizontal swipe ends during which row taps are suppressed.
    static let tapSuppressWindow: Duration = .milliseconds(300)

    enum ReleaseOutcome: Equatable {
        case closed
        case open
        case fullSwipeClose
    }

    static func fullSwipeDistance(rowWidth: CGFloat) -> CGFloat {
        max(revealedWidth + 36, rowWidth * fullSwipeFraction)
    }

    static func isFullSwipe(offset: CGFloat, rowWidth: CGFloat) -> Bool {
        rowWidth > 0 && -offset >= fullSwipeDistance(rowWidth: rowWidth)
    }

    static func shouldBeginHorizontalPan(velocity: CGPoint, isOpen: Bool) -> Bool {
        guard abs(velocity.x) > abs(velocity.y) * 1.25 else { return false }
        return isOpen || velocity.x < 0
    }

    static func shouldIgnoreTap(isDragging: Bool, isOpen: Bool, sinceDragEnded: Duration?) -> Bool {
        if isDragging || isOpen { return true }
        if let sinceDragEnded, sinceDragEnded < tapSuppressWindow { return true }
        return false
    }

    /// Horizontal offset for the trailing action strip so it slides in cleanly from the
    /// right edge attached behind the row, never overlapping underneath the sliding pill.
    static func slideOffset(revealWidth: CGFloat) -> CGFloat {
        max(0, revealedWidth - max(0, revealWidth))
    }

    static func outcome(offset: CGFloat, predictedEndOffset: CGFloat, rowWidth: CGFloat) -> ReleaseOutcome {
        let travel = -offset
        let predicted = -predictedEndOffset
        if isFullSwipe(offset: offset, rowWidth: rowWidth) {
            return .fullSwipeClose
        }
        if rowWidth > 0, travel >= rowWidth * fastFullSwipeFraction, predicted >= fullSwipeDistance(rowWidth: rowWidth) {
            return .fullSwipeClose
        }
        if travel >= openThreshold || predicted >= revealedWidth * 0.75 {
            return .open
        }
        return .closed
    }
}

/// Synchronous reference-backed tap gate so horizontal drag state transitions
/// are visible immediately to tap handlers without waiting for a SwiftUI render pass.
private final class SwipeTapGate {
    var isDragging = false
    var lastDragEnd: ContinuousClock.Instant?
}

/// Native UIKit horizontal pan recognizer that rejects vertical gestures in
/// `gestureRecognizerShouldBegin(_:)` so enclosing `ScrollView` vertical scrolling
/// is never blocked or stolen, while cancelling taps during horizontal swipes.
private struct HorizontalPanOverlay: UIViewRepresentable {
    var enabled: Bool
    var isOpen: Bool
    var onChanged: (CGFloat) -> Void
    var onEnded: (CGFloat, CGFloat) -> Void
    var onCancelled: () -> Void
    var onTap: () -> Void

    func makeCoordinator() -> Coordinator {
        Coordinator(parent: self)
    }

    func makeUIView(context: Context) -> UIView {
        let view = UIView()
        view.backgroundColor = .clear
        view.isAccessibilityElement = false
        let pan = UIPanGestureRecognizer(target: context.coordinator, action: #selector(Coordinator.handlePan(_:)))
        pan.delegate = context.coordinator
        pan.cancelsTouchesInView = true
        let tap = UITapGestureRecognizer(target: context.coordinator, action: #selector(Coordinator.handleTap(_:)))
        tap.require(toFail: pan)
        tap.cancelsTouchesInView = false
        view.addGestureRecognizer(pan)
        view.addGestureRecognizer(tap)
        context.coordinator.pan = pan
        context.coordinator.tap = tap
        return view
    }

    func updateUIView(_ uiView: UIView, context: Context) {
        context.coordinator.parent = self
        context.coordinator.pan?.isEnabled = enabled
    }

    final class Coordinator: NSObject, UIGestureRecognizerDelegate {
        var parent: HorizontalPanOverlay
        weak var pan: UIPanGestureRecognizer?
        weak var tap: UITapGestureRecognizer?

        init(parent: HorizontalPanOverlay) {
            self.parent = parent
        }

        func gestureRecognizerShouldBegin(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
            guard gestureRecognizer === pan, let p = gestureRecognizer as? UIPanGestureRecognizer else {
                return true
            }
            guard parent.enabled else { return false }
            let v = p.velocity(in: p.view)
            return TabSwipeGeometry.shouldBeginHorizontalPan(velocity: v, isOpen: parent.isOpen)
        }

        @objc func handlePan(_ recognizer: UIPanGestureRecognizer) {
            let tx = recognizer.translation(in: recognizer.view).x
            let vx = recognizer.velocity(in: recognizer.view).x
            switch recognizer.state {
            case .began, .changed:
                parent.onChanged(tx)
            case .ended:
                let predicted = tx + vx * 0.15
                parent.onEnded(tx, predicted)
            case .cancelled, .failed:
                parent.onCancelled()
            default:
                break
            }
        }

        @objc func handleTap(_ recognizer: UITapGestureRecognizer) {
            if recognizer.state == .ended {
                parent.onTap()
            }
        }
    }
}

/// Horizontal swipe-to-action wrapper for sidebar and host-list tab rows inside a `ScrollView`.
///
/// Uses a native `UIPanGestureRecognizer` that yields vertical drags to the enclosing `ScrollView`
/// via `gestureRecognizerShouldBegin(_:)`, while sliding in two translucent iOS 26 Liquid Glass
/// circular icons (blue **Rename** beside red **Close**) on horizontal left swipe. Swiping all
/// the way across triggers **Close** (which asks for confirmation).
struct TabSwipeRow<Content: View>: View {
    let rowID: String
    @Binding var openRowID: String?
    var enabled = true
    let onTap: () -> Void
    let onRename: () -> Void
    let onClose: () -> Void
    @ViewBuilder let content: () -> Content

    @Environment(\.accessibilityReduceMotion) private var still
    @State private var rowWidth: CGFloat = 0
    @State private var dragOffset: CGFloat = 0
    @State private var baseOffset: CGFloat = 0
    @State private var isDragging = false
    @State private var crossedOpenThreshold = false
    @State private var isFullSwipeArmed = false
    @State private var tapGate = SwipeTapGate()

    private var currentOffset: CGFloat {
        min(0, baseOffset + dragOffset)
    }

    private var revealWidth: CGFloat {
        max(0, -currentOffset)
    }

    private var isRowOpen: Bool {
        openRowID == rowID || baseOffset != 0
    }

    private var settleAnimation: Animation {
        still ? .easeInOut(duration: 0.15) : .spring(duration: 0.3, bounce: 0.14)
    }

    var body: some View {
        ZStack(alignment: .trailing) {
            if revealWidth > 0.5 {
                actionStrip
                    .offset(x: TabSwipeGeometry.slideOffset(revealWidth: revealWidth))
            }

            content()
                .offset(x: currentOffset)
                .overlay {
                    HorizontalPanOverlay(
                        enabled: enabled,
                        isOpen: isRowOpen,
                        onChanged: handlePanChanged,
                        onEnded: handlePanEnded,
                        onCancelled: handlePanCancelled,
                        onTap: { handleTap(onTap) }
                    )
                    .offset(x: currentOffset)
                }
        }
        // Clip horizontally so off-screen icons slide cleanly from the right edge,
        // while leaving vertical headroom for Liquid Glass specular rims and shadows.
        .mask { Rectangle().padding(.vertical, -10) }
        .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { rowWidth = $0 }
        .onChange(of: openRowID) { _, next in
            if next != rowID, baseOffset != 0 {
                withAnimation(settleAnimation) {
                    baseOffset = 0
                    dragOffset = 0
                }
            }
        }
    }

    private var actionStrip: some View {
        let closeWidth = isFullSwipeArmed
            ? max(TabSwipeGeometry.buttonSize, revealWidth - TabSwipeGeometry.leadingGap - TabSwipeGeometry.trailingPadding)
            : TabSwipeGeometry.buttonSize

        return GlassEffectContainer(spacing: TabSwipeGeometry.buttonSpacing) {
            HStack(spacing: TabSwipeGeometry.buttonSpacing) {
                if !isFullSwipeArmed {
                    Button {
                        UISelectionFeedbackGenerator().selectionChanged()
                        closeRow()
                        onRename()
                    } label: {
                        Image(systemName: "pencil")
                            .font(.system(size: 14, weight: .semibold))
                            .foregroundStyle(.white)
                            .frame(width: TabSwipeGeometry.buttonSize, height: TabSwipeGeometry.buttonSize)
                            .contentShape(Circle())
                            .glassEffect(.regular.tint(.blue.opacity(0.28)).interactive(), in: .circle)
                    }
                    .buttonStyle(.plain)
                    .transition(.opacity)
                    .accessibilityLabel("Rename Tab")
                }

                Button {
                    UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                    closeRow()
                    onClose()
                } label: {
                    Image(systemName: "xmark")
                        .font(.system(size: 14, weight: .semibold))
                        .foregroundStyle(.white)
                        .frame(width: closeWidth, height: TabSwipeGeometry.buttonSize)
                        .contentShape(Capsule())
                        .glassEffect(.regular.tint(.red.opacity(0.32)).interactive(), in: .capsule)
                }
                .buttonStyle(.plain)
                .accessibilityLabel("Close Tab")
            }
            .padding(.trailing, TabSwipeGeometry.trailingPadding)
        }
        .animation(still ? .easeInOut(duration: 0.15) : .spring(duration: 0.26, bounce: 0.16), value: isFullSwipeArmed)
    }

    private func handleTap(_ action: () -> Void) {
        let sinceEnd = tapGate.lastDragEnd.map { ContinuousClock.now - $0 }
        let dragging = isDragging || tapGate.isDragging
        if TabSwipeGeometry.shouldIgnoreTap(isDragging: dragging, isOpen: isRowOpen, sinceDragEnded: sinceEnd) {
            if isRowOpen && !dragging && (sinceEnd.map { $0 >= TabSwipeGeometry.tapSuppressWindow } ?? true) {
                closeRow()
            }
            return
        }
        action()
    }

    private func handlePanChanged(_ dx: CGFloat) {
        if !isDragging {
            isDragging = true
            tapGate.isDragging = true
            if openRowID != rowID { openRowID = rowID }
        }
        let raw = baseOffset + dx
        let clamped = min(0, max(-max(rowWidth, TabSwipeGeometry.revealedWidth), raw))
        dragOffset = clamped - baseOffset
        let crossed = -clamped >= TabSwipeGeometry.openThreshold
        if crossed != crossedOpenThreshold {
            crossedOpenThreshold = crossed
            if crossed && baseOffset == 0 {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
            }
        }
        let armed = TabSwipeGeometry.isFullSwipe(offset: clamped, rowWidth: rowWidth)
        if armed != isFullSwipeArmed {
            isFullSwipeArmed = armed
            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        }
    }

    private func handlePanEnded(_ dx: CGFloat, _ predictedDx: CGFloat) {
        guard isDragging else { return }
        isDragging = false
        tapGate.isDragging = false
        crossedOpenThreshold = false
        isFullSwipeArmed = false
        tapGate.lastDragEnd = ContinuousClock.now
        let finalOffset = min(0, baseOffset + dragOffset)
        let predicted = min(0, baseOffset + predictedDx)
        let outcome = TabSwipeGeometry.outcome(
            offset: finalOffset,
            predictedEndOffset: predicted,
            rowWidth: rowWidth
        )
        switch outcome {
        case .fullSwipeClose:
            closeRow()
            onClose()
        case .open:
            withAnimation(settleAnimation) {
                baseOffset = -TabSwipeGeometry.revealedWidth
                dragOffset = 0
            }
            openRowID = rowID
        case .closed:
            closeRow()
        }
    }

    private func handlePanCancelled() {
        guard isDragging || tapGate.isDragging else { return }
        isDragging = false
        tapGate.isDragging = false
        crossedOpenThreshold = false
        isFullSwipeArmed = false
        tapGate.lastDragEnd = ContinuousClock.now
        withAnimation(settleAnimation) { dragOffset = 0 }
    }

    private func closeRow() {
        isFullSwipeArmed = false
        withAnimation(settleAnimation) {
            baseOffset = 0
            dragOffset = 0
        }
        if openRowID == rowID { openRowID = nil }
    }
}
