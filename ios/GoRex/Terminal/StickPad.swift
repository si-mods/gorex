import UIKit

/// The arrow stick while held: a disc over its capsule, the quarter it points
/// to lit, and a knob at its centre.
final class StickPad: UIView {
    /// Drag distance from the button's centre before an arrow fires, matching
    /// the centre knob's radius so small thumb moves steer without pulling
    /// into the bottom system gesture zone.
    static let deadZone: CGFloat = 8

    /// Maps a drag offset from the stick's centre to the dominant arrow key,
    /// or `nil` while inside `deadZone`.
    static func direction(dx: CGFloat, dy: CGFloat) -> String? {
        guard max(abs(dx), abs(dy)) > deadZone else { return nil }
        return abs(dx) > abs(dy)
            ? (dx > 0 ? "arrow_right" : "arrow_left")
            : (dy > 0 ? "arrow_down" : "arrow_up")
    }

    var arrow: String? { didSet { setNeedsDisplay() } }

    init() {
        super.init(frame: CGRect(x: 0, y: 0, width: 56, height: 56))
        isOpaque = false
        isHidden = true
        isUserInteractionEnabled = false
    }

    required init?(coder: NSCoder) { fatalError() }

    override func draw(_ rect: CGRect) {
        let c = CGPoint(x: bounds.midX, y: bounds.midY), r = bounds.width / 2 - 0.5
        let disc = UIBezierPath(ovalIn: bounds.insetBy(dx: 0.5, dy: 0.5))
        UIColor(white: 0.3, alpha: 1).setFill()
        disc.fill()
        let angles = ["arrow_right": 0.0, "arrow_down": 0.5, "arrow_left": 1.0, "arrow_up": 1.5]
        if let a = arrow.flatMap({ angles[$0] }).map({ CGFloat($0) * .pi }) {
            let wedge = UIBezierPath()
            wedge.move(to: c)
            wedge.addArc(withCenter: c, radius: r, startAngle: a - .pi / 4, endAngle: a + .pi / 4, clockwise: true)
            wedge.close()
            UIColor(red: 0.31, green: 0.45, blue: 0.42, alpha: 1).setFill()
            wedge.fill()
        }
        UIColor(white: 1, alpha: 0.25).setStroke()
        disc.lineWidth = 1
        disc.stroke()
        UIColor(white: 0.13, alpha: 1).setFill()
        UIBezierPath(arcCenter: c, radius: Self.deadZone, startAngle: 0, endAngle: 2 * .pi, clockwise: true).fill()
    }
}
