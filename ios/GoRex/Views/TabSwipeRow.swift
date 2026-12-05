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
    /// Brief window after a horizontal swipe ends during which the simultaneous
    /// row `Button` touch-up is suppressed so releasing a swipe never opens the terminal.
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
    @State private var rowWidth: CGFloat = 0
    @State private var dragOffset: CGFloat = 0
    @State private var baseOffset: CGFloat = 0
    @State private var isDragging = false
    @State private var crossedOpenThreshold = false
    @State private var isFullSwipeArmed = false
    @State private var tapGate = SwipeTapGate()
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
        }
        // Clip horizontally so off-screen icons slide cleanly from the right edge,
        // while leaving vertical headroom for Liquid Glass specular rims and shadows.
        .mask { Rectangle().padding(.vertical, -10) }
        .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { rowWidth = $0 }
        .onChange(of: gestureActive) { wasActive, nowActive in
            // If iOS cancels the DragGesture without calling onEnded, clean up drag state.
            if wasActive && !nowActive && (isDragging || tapGate.isDragging) {
                isDragging = false
                tapGate.isDragging = false
                crossedOpenThreshold = false
                isFullSwipeArmed = false
                tapGate.lastDragEnd = ContinuousClock.now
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
        let isOpen = openRowID == rowID || baseOffset != 0
        let sinceEnd = tapGate.lastDragEnd.map { ContinuousClock.now - $0 }
        let dragging = isDragging || tapGate.isDragging
        if TabSwipeGeometry.shouldIgnoreTap(isDragging: dragging, isOpen: isOpen, sinceDragEnded: sinceEnd) {
            if isOpen && !dragging && (sinceEnd.map { $0 >= TabSwipeGeometry.tapSuppressWindow } ?? true) {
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
            .onEnded { value in
                guard isDragging else { return }
                isDragging = false
                tapGate.isDragging = false
                crossedOpenThreshold = false
                isFullSwipeArmed = false
                tapGate.lastDragEnd = ContinuousClock.now
                let finalOffset = min(0, baseOffset + dragOffset)
                let predicted = min(0, baseOffset + value.predictedEndTranslation.width)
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
