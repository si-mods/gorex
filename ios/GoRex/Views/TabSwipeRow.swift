import SwiftUI
import UIKit

/// Pure swipe-threshold geometry for `TabSwipeRow`, separated for unit testing.
enum TabSwipeGeometry {
    static let actionWidth: CGFloat = 64
    static let revealedWidth: CGFloat = actionWidth * 2
    static let openThreshold: CGFloat = 56
    static let fullSwipeFraction: CGFloat = 0.55
    static let fastFullSwipeFraction: CGFloat = 0.45

    enum ReleaseOutcome: Equatable {
        case closed
        case open
        case fullSwipeClose
    }

    static func fullSwipeDistance(rowWidth: CGFloat) -> CGFloat {
        max(revealedWidth + 32, rowWidth * fullSwipeFraction)
    }

    static func isFullSwipe(offset: CGFloat, rowWidth: CGFloat) -> Bool {
        rowWidth > 0 && -offset >= fullSwipeDistance(rowWidth: rowWidth)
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

/// Horizontal swipe-to-action wrapper for sidebar and host-list tab rows inside a `ScrollView`.
///
/// Swiping left reveals a blue **Rename** action next to a red **Close** action.
/// Swiping all the way across expands **Close** with haptic feedback and closes the tab on release.
struct TabSwipeRow<Content: View, ClipShape: Shape>: View {
    let rowID: String
    @Binding var openRowID: String?
    var enabled = true
    let clipShape: ClipShape
    let onRename: () -> Void
    let onClose: () -> Void
    @ViewBuilder let content: () -> Content

    @Environment(\.accessibilityReduceMotion) private var still
    @State private var rowWidth: CGFloat = 0
    @State private var dragOffset: CGFloat = 0
    @State private var baseOffset: CGFloat = 0
    @State private var isDragging = false
    @State private var isFullSwipeArmed = false

    private var currentOffset: CGFloat {
        min(0, baseOffset + dragOffset)
    }

    private var revealWidth: CGFloat {
        max(0, -currentOffset)
    }

    var body: some View {
        ZStack(alignment: .trailing) {
            if revealWidth > 0.5 {
                actionStrip
            }

            content()
                .offset(x: currentOffset)
                .contentShape(Rectangle())
                .simultaneousGesture(swipeGesture, including: enabled ? .all : .none)
                .highPriorityGesture(
                    TapGesture().onEnded { closeRow() },
                    including: openRowID == rowID ? .all : .none
                )
        }
        .clipShape(clipShape)
        .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { rowWidth = $0 }
        .onChange(of: openRowID) { _, next in
            if next != rowID, baseOffset != 0 {
                withAnimation(still ? .easeInOut(duration: 0.15) : .snappy(duration: 0.24)) {
                    baseOffset = 0
                    dragOffset = 0
                }
            }
        }
    }

    private var actionStrip: some View {
        HStack(spacing: 0) {
            if !isFullSwipeArmed {
                Button {
                    closeRow()
                    onRename()
                } label: {
                    VStack(spacing: 2) {
                        Image(systemName: "pencil")
                            .font(.system(size: 14, weight: .semibold))
                        Text("Rename")
                            .font(.system(size: 10, weight: .medium))
                    }
                    .foregroundStyle(.white)
                    .frame(width: min(TabSwipeGeometry.actionWidth, revealWidth * 0.5))
                    .frame(maxHeight: .infinity)
                    .background(Color.blue)
                }
                .buttonStyle(.plain)
                .accessibilityLabel("Rename Tab")
            }

            Button {
                closeRow()
                onClose()
            } label: {
                VStack(spacing: 2) {
                    Image(systemName: "xmark")
                        .font(.system(size: 14, weight: .semibold))
                    Text("Close")
                        .font(.system(size: 10, weight: .medium))
                }
                .foregroundStyle(.white)
                .frame(width: isFullSwipeArmed ? revealWidth : max(TabSwipeGeometry.actionWidth, revealWidth - TabSwipeGeometry.actionWidth))
                .frame(maxHeight: .infinity)
                .background(Color.red)
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Close Tab")
        }
        .frame(width: revealWidth)
        .animation(still ? nil : .snappy(duration: 0.18), value: isFullSwipeArmed)
    }

    private var swipeGesture: some Gesture {
        DragGesture(minimumDistance: 12, coordinateSpace: .local)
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
                let raw = baseOffset + dx
                let clamped = min(0, max(-max(rowWidth, TabSwipeGeometry.revealedWidth), raw))
                dragOffset = clamped - baseOffset

                let armed = TabSwipeGeometry.isFullSwipe(offset: clamped, rowWidth: rowWidth)
                if armed != isFullSwipeArmed {
                    isFullSwipeArmed = armed
                    UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                }
            }
            .onEnded { value in
                guard isDragging else { return }
                isDragging = false
                let finalOffset = min(0, baseOffset + dragOffset)
                let predicted = min(0, baseOffset + value.predictedEndTranslation.width)
                let outcome = TabSwipeGeometry.outcome(
                    offset: finalOffset,
                    predictedEndOffset: predicted,
                    rowWidth: rowWidth
                )
                isFullSwipeArmed = false
                switch outcome {
                case .fullSwipeClose:
                    withAnimation(still ? .easeInOut(duration: 0.15) : .snappy(duration: 0.2)) {
                        baseOffset = 0
                        dragOffset = 0
                    }
                    if openRowID == rowID { openRowID = nil }
                    onClose()
                case .open:
                    withAnimation(still ? .easeInOut(duration: 0.15) : .snappy(duration: 0.24)) {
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
        withAnimation(still ? .easeInOut(duration: 0.15) : .snappy(duration: 0.24)) {
            baseOffset = 0
            dragOffset = 0
        }
        if openRowID == rowID { openRowID = nil }
    }
}
