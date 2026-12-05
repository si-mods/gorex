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
    /// Rubber-band damping factor when dragging past `revealedWidth`.
    static let overdragResistance: CGFloat = 0.25
    /// Brief window after a horizontal swipe ends during which the simultaneous
    /// row `Button` touch-up is suppressed so releasing a swipe never opens the terminal.
    static let tapSuppressWindow: Duration = .milliseconds(300)

    enum ReleaseOutcome: Equatable {
        case closed
        case open
    }

    static func shouldIgnoreTap(isDragging: Bool, isOpen: Bool, sinceDragEnded: Duration?) -> Bool {
        if isDragging || isOpen { return true }
        if let sinceDragEnded, sinceDragEnded < tapSuppressWindow { return true }
        return false
    }

    /// Clamps and rubber-bands left drag offset so swiping all the way across never
    /// auto-closes the tab; it gently resists past `revealedWidth` and snaps open.
    static func clampedOffset(raw: CGFloat) -> CGFloat {
        if raw >= 0 { return 0 }
        let travel = -raw
        if travel <= revealedWidth { return raw }
        let extra = (travel - revealedWidth) * overdragResistance
        return -(revealedWidth + extra)
    }

    /// Horizontal offset for the trailing action strip so it slides in cleanly from the
    /// right edge attached behind the row, never overlapping underneath the sliding pill.
    static func slideOffset(revealWidth: CGFloat) -> CGFloat {
        max(0, revealedWidth - max(0, revealWidth))
    }

    static func outcome(offset: CGFloat, predictedEndOffset: CGFloat) -> ReleaseOutcome {
        let travel = -offset
        let predicted = -predictedEndOffset
        if travel >= openThreshold || predicted >= revealedWidth * 0.75 {
            return .open
        }
        return .closed
    }
}

/// Horizontal swipe-to-action wrapper for sidebar and host-list tab rows inside a `ScrollView`.
///
/// Swiping left slides in two translucent iOS 26 Liquid Glass circular icons from the trailing
/// edge: a blue **Rename** button beside a red **Close** button. Dragging further rubber-bands
/// and snaps open rather than auto-deleting; tapping **Close** triggers the confirmation flow.
struct TabSwipeRow<Content: View>: View {
    let rowID: String
    @Binding var openRowID: String?
    var enabled = true
    let onRename: () -> Void
    let onClose: () -> Void
    @ViewBuilder let content: (_ guardTap: @escaping (@escaping () -> Void) -> Void) -> Content

    @Environment(\.accessibilityReduceMotion) private var still
    @State private var dragOffset: CGFloat = 0
    @State private var baseOffset: CGFloat = 0
    @State private var isDragging = false
    @State private var crossedOpenThreshold = false
    @State private var lastDragEnd: ContinuousClock.Instant?
    @GestureState private var gestureActive = false

    private var currentOffset: CGFloat {
        min(0, baseOffset + dragOffset)
    }

    private var revealWidth: CGFloat {
        max(0, -currentOffset)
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

            content(handleTap)
                .offset(x: currentOffset)
                .contentShape(Rectangle())
                .simultaneousGesture(swipeGesture, including: enabled ? .all : .none)
                .highPriorityGesture(
                    TapGesture().onEnded { closeRow() },
                    including: openRowID == rowID ? .all : .none
                )
        }
        // Clip horizontally so off-screen icons slide cleanly from the right edge,
        // while leaving vertical headroom for Liquid Glass specular rims and shadows.
        .mask { Rectangle().padding(.vertical, -10) }
        .onChange(of: gestureActive) { wasActive, nowActive in
            // If iOS cancels the DragGesture without calling onEnded, clean up drag state.
            if wasActive && !nowActive && isDragging {
                isDragging = false
                crossedOpenThreshold = false
                lastDragEnd = ContinuousClock.now
                withAnimation(settleAnimation) { dragOffset = 0 }
            }
        }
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
        GlassEffectContainer(spacing: TabSwipeGeometry.buttonSpacing) {
            HStack(spacing: TabSwipeGeometry.buttonSpacing) {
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
                .accessibilityLabel("Rename Tab")

                Button {
                    UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                    closeRow()
                    onClose()
                } label: {
                    Image(systemName: "xmark")
                        .font(.system(size: 14, weight: .semibold))
                        .foregroundStyle(.white)
                        .frame(width: TabSwipeGeometry.buttonSize, height: TabSwipeGeometry.buttonSize)
                        .contentShape(Circle())
                        .glassEffect(.regular.tint(.red.opacity(0.32)).interactive(), in: .circle)
                }
                .buttonStyle(.plain)
                .accessibilityLabel("Close Tab")
            }
            .padding(.trailing, TabSwipeGeometry.trailingPadding)
        }
    }

    private func handleTap(_ action: () -> Void) {
        let isOpen = openRowID == rowID || baseOffset != 0
        let sinceEnd = lastDragEnd.map { ContinuousClock.now - $0 }
        if TabSwipeGeometry.shouldIgnoreTap(isDragging: isDragging, isOpen: isOpen, sinceDragEnded: sinceEnd) {
            if isOpen && !isDragging && (sinceEnd.map { $0 >= TabSwipeGeometry.tapSuppressWindow } ?? true) {
                closeRow()
            }
            return
        }
        action()
    }

    private var swipeGesture: some Gesture {
        DragGesture(minimumDistance: 12, coordinateSpace: .local)
            .updating($gestureActive) { _, state, _ in state = true }
            .onChanged { value in
                let dx = value.translation.width
                let dy = value.translation.height
                if !isDragging {
                    // Yield to vertical scrolling unless the gesture is clearly horizontal.
                    guard abs(dx) > abs(dy) * 1.25 else { return }
                    // Only start a swipe left from closed, or either direction when already open.
                    guard baseOffset < 0 || dx < 0 else { return }
                    isDragging = true
                    if openRowID != rowID { openRowID = rowID }
                }
                let clamped = TabSwipeGeometry.clampedOffset(raw: baseOffset + dx)
                dragOffset = clamped - baseOffset
                let crossed = -clamped >= TabSwipeGeometry.openThreshold
                if crossed != crossedOpenThreshold {
                    crossedOpenThreshold = crossed
                    if crossed && baseOffset == 0 {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    }
                }
            }
            .onEnded { value in
                guard isDragging else { return }
                isDragging = false
                crossedOpenThreshold = false
                lastDragEnd = ContinuousClock.now
                let finalOffset = min(0, baseOffset + dragOffset)
                let predicted = min(0, baseOffset + value.predictedEndTranslation.width)
                let outcome = TabSwipeGeometry.outcome(
                    offset: finalOffset,
                    predictedEndOffset: predicted
                )
                switch outcome {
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
    }

    private func closeRow() {
        withAnimation(settleAnimation) {
            baseOffset = 0
            dragOffset = 0
        }
        if openRowID == rowID { openRowID = nil }
    }
}
