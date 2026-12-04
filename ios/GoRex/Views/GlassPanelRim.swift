import SwiftUI

/// Visual role of a panel or card surface adopting the Rex-inspired
/// Liquid Glass edge treatment (`docs/IOS-042-liquid-glass-panels.md`).
enum GlassPanelRole: Equatable, Sendable {
    /// A tiled terminal pane card on the iPad multiplexer canvas.
    case tiledPane(focused: Bool)
    /// The floating Liquid Glass iPad vertical sidebar (expanded or compact rail).
    case sidebarPanel
    /// A project or group card in `HostSection`.
    case card(active: Bool)
}

/// Pure, testable optical parameters for a glass panel rim and focus depth,
/// modeled after Rex's Modern material (`outerRimLayer`, top-biased `plusLighter`
/// specular hairline, and knockout top inner bevel glow).
struct GlassPanelRimSpec: Equatable, Sendable {
    /// Width of the dark outside contact hairline that anchors the bright rim.
    let outerRimWidth: CGFloat
    /// Opacity of the black outside contact hairline.
    let outerRimOpacity: Double
    /// Whether the outer contact rim uses `.plusDarker` blending (light surfaces).
    let outerUsesPlusDarker: Bool

    /// Width of the inside specular hairline.
    let innerRimWidth: CGFloat
    /// 4-stop vertical white opacities at locations `[0.0, 0.28, 0.78, 1.0]`.
    let innerTopOpacity: Double
    let innerUpperMidOpacity: Double
    let innerLowerMidOpacity: Double
    let innerBottomOpacity: Double
    /// Whether the inner hairline uses `.plusLighter` blending (dark surfaces).
    let innerUsesPlusLighter: Bool

    /// Soft top inner bevel glow opacity (`0` when disabled or Reduce Transparency is on).
    let bevelGlowOpacity: Double
    let bevelGlowBlur: CGFloat
    let bevelGlowOffsetY: CGFloat

    /// Content opacity for focus depth (`1.0` for focused/default, dimmed for unfocused tiled panes).
    let contentOpacity: Double

    /// Elevation drop shadow parameters (`0` opacity for flat cards).
    let shadowOpacity: Double
    let shadowRadius: CGFloat
    let shadowOffsetY: CGFloat

    static let gradientLocations: [CGFloat] = [0.0, 0.28, 0.78, 1.0]

    static func resolve(
        role: GlassPanelRole,
        isDark: Bool,
        reduceTransparency: Bool = false,
        increaseContrast: Bool = false
    ) -> GlassPanelRimSpec {
        let rimWidth: CGFloat = increaseContrast ? 1.0 : 0.75
        let glowAllowed = !reduceTransparency

        switch role {
        case .tiledPane(let focused):
            let outerOpacity: Double = if isDark {
                increaseContrast ? (focused ? 0.65 : 0.48) : (focused ? 0.48 : 0.34)
            } else {
                increaseContrast ? (focused ? 0.24 : 0.18) : (focused ? 0.09 : 0.06)
            }
            let inner: (Double, Double, Double, Double) = if isDark {
                if focused {
                    increaseContrast ? (0.36, 0.16, 0.10, 0.16) : (0.24, 0.08, 0.04, 0.09)
                } else {
                    increaseContrast ? (0.20, 0.09, 0.05, 0.09) : (0.12, 0.04, 0.02, 0.04)
                }
            } else {
                if focused {
                    increaseContrast ? (0.85, 0.42, 0.18, 0.32) : (0.78, 0.34, 0.14, 0.28)
                } else {
                    increaseContrast ? (0.55, 0.26, 0.12, 0.20) : (0.46, 0.20, 0.08, 0.14)
                }
            }
            let bevel: Double = glowAllowed
                ? (isDark ? (focused ? 0.16 : 0.07) : (focused ? 0.42 : 0.20))
                : 0
            return GlassPanelRimSpec(
                outerRimWidth: rimWidth,
                outerRimOpacity: outerOpacity,
                outerUsesPlusDarker: !isDark && !increaseContrast,
                innerRimWidth: rimWidth,
                innerTopOpacity: inner.0,
                innerUpperMidOpacity: inner.1,
                innerLowerMidOpacity: inner.2,
                innerBottomOpacity: inner.3,
                innerUsesPlusLighter: isDark && !reduceTransparency,
                bevelGlowOpacity: bevel,
                bevelGlowBlur: focused ? 1.8 : 1.2,
                bevelGlowOffsetY: focused ? 1.0 : 0.75,
                contentOpacity: focused ? 1.0 : 0.82,
                shadowOpacity: isDark ? (focused ? 0.34 : 0.16) : (focused ? 0.14 : 0.06),
                shadowRadius: focused ? 14 : 7,
                shadowOffsetY: focused ? 5 : 2
            )

        case .sidebarPanel:
            let outerOpacity: Double = if isDark {
                increaseContrast ? 0.60 : 0.42
            } else {
                increaseContrast ? 0.22 : 0.08
            }
            let inner: (Double, Double, Double, Double) = if isDark {
                increaseContrast ? (0.34, 0.14, 0.08, 0.14) : (0.22, 0.08, 0.04, 0.08)
            } else {
                increaseContrast ? (0.86, 0.40, 0.18, 0.30) : (0.76, 0.32, 0.14, 0.24)
            }
            let bevel: Double = glowAllowed ? (isDark ? 0.14 : 0.36) : 0
            return GlassPanelRimSpec(
                outerRimWidth: rimWidth,
                outerRimOpacity: outerOpacity,
                outerUsesPlusDarker: !isDark && !increaseContrast,
                innerRimWidth: rimWidth,
                innerTopOpacity: inner.0,
                innerUpperMidOpacity: inner.1,
                innerLowerMidOpacity: inner.2,
                innerBottomOpacity: inner.3,
                innerUsesPlusLighter: isDark && !reduceTransparency,
                bevelGlowOpacity: bevel,
                bevelGlowBlur: 1.6,
                bevelGlowOffsetY: 1.0,
                contentOpacity: 1.0,
                shadowOpacity: isDark ? 0.28 : 0.10,
                shadowRadius: 16,
                shadowOffsetY: 4
            )

        case .card(let active):
            let outerOpacity: Double = if isDark {
                increaseContrast ? 0.46 : (active ? 0.34 : 0.26)
            } else {
                increaseContrast ? 0.20 : (active ? 0.09 : 0.06)
            }
            let inner: (Double, Double, Double, Double) = if isDark {
                if active {
                    increaseContrast ? (0.28, 0.12, 0.06, 0.10) : (0.18, 0.06, 0.03, 0.06)
                } else {
                    increaseContrast ? (0.20, 0.08, 0.04, 0.07) : (0.12, 0.04, 0.02, 0.04)
                }
            } else {
                if active {
                    increaseContrast ? (0.80, 0.36, 0.16, 0.24) : (0.72, 0.30, 0.12, 0.20)
                } else {
                    increaseContrast ? (0.68, 0.28, 0.12, 0.18) : (0.58, 0.22, 0.08, 0.14)
                }
            }
            let bevel: Double = glowAllowed
                ? (isDark ? (active ? 0.10 : 0.06) : (active ? 0.28 : 0.18))
                : 0
            return GlassPanelRimSpec(
                outerRimWidth: rimWidth,
                outerRimOpacity: outerOpacity,
                outerUsesPlusDarker: !isDark && !increaseContrast,
                innerRimWidth: rimWidth,
                innerTopOpacity: inner.0,
                innerUpperMidOpacity: inner.1,
                innerLowerMidOpacity: inner.2,
                innerBottomOpacity: inner.3,
                innerUsesPlusLighter: isDark && !reduceTransparency,
                bevelGlowOpacity: bevel,
                bevelGlowBlur: 1.2,
                bevelGlowOffsetY: 0.75,
                contentOpacity: 1.0,
                shadowOpacity: 0,
                shadowRadius: 0,
                shadowOffsetY: 0
            )
        }
    }
}

/// Applies the three-layer Rex-inspired optical glass rim (outer contact hairline,
/// top-biased inner specular hairline, and subtle top inner bevel glow) plus
/// role-appropriate elevation shadow.
private struct GlassPanelRimModifier: ViewModifier {
    let cornerRadius: CGFloat
    let role: GlassPanelRole
    let scheme: ColorScheme

    @Environment(\.accessibilityReduceTransparency) private var reduceTransparency
    @Environment(\.colorSchemeContrast) private var contrast

    func body(content: Content) -> some View {
        let spec = GlassPanelRimSpec.resolve(
            role: role,
            isDark: scheme == .dark,
            reduceTransparency: reduceTransparency,
            increaseContrast: contrast == .increased
        )
        let shape = RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
        let outerShape = RoundedRectangle(cornerRadius: cornerRadius + spec.outerRimWidth, style: .continuous)

        content
            .overlay {
                ZStack {
                    if spec.bevelGlowOpacity > 0 {
                        shape
                            .stroke(Color.white.opacity(spec.bevelGlowOpacity), lineWidth: 2)
                            .blur(radius: spec.bevelGlowBlur)
                            .offset(y: spec.bevelGlowOffsetY)
                            .mask(shape)
                    }

                    innerHairline(shape: shape, spec: spec)
                }
                .allowsHitTesting(false)
            }
            .background {
                outerContactRim(shape: outerShape, spec: spec)
                    .padding(-spec.outerRimWidth)
                    .allowsHitTesting(false)
            }
            .shadow(
                color: spec.shadowOpacity > 0 ? .black.opacity(spec.shadowOpacity) : .clear,
                radius: spec.shadowRadius,
                y: spec.shadowOffsetY
            )
    }

    @ViewBuilder
    private func innerHairline(shape: RoundedRectangle, spec: GlassPanelRimSpec) -> some View {
        let gradient = LinearGradient(
            stops: [
                .init(color: .white.opacity(spec.innerTopOpacity), location: GlassPanelRimSpec.gradientLocations[0]),
                .init(color: .white.opacity(spec.innerUpperMidOpacity), location: GlassPanelRimSpec.gradientLocations[1]),
                .init(color: .white.opacity(spec.innerLowerMidOpacity), location: GlassPanelRimSpec.gradientLocations[2]),
                .init(color: .white.opacity(spec.innerBottomOpacity), location: GlassPanelRimSpec.gradientLocations[3]),
            ],
            startPoint: .top,
            endPoint: .bottom
        )
        if spec.innerUsesPlusLighter {
            shape
                .strokeBorder(gradient, lineWidth: spec.innerRimWidth)
                .blendMode(.plusLighter)
        } else {
            shape
                .strokeBorder(gradient, lineWidth: spec.innerRimWidth)
        }
    }

    @ViewBuilder
    private func outerContactRim(shape: RoundedRectangle, spec: GlassPanelRimSpec) -> some View {
        let stroke = shape.strokeBorder(Color.black.opacity(spec.outerRimOpacity), lineWidth: spec.outerRimWidth)
        if spec.outerUsesPlusDarker {
            stroke.blendMode(.plusDarker)
        } else {
            stroke
        }
    }
}

extension View {
    /// Adds Rex-inspired dual-layer specular glass rim + optional elevation shadow.
    func glassPanelRim(cornerRadius: CGFloat, role: GlassPanelRole, scheme: ColorScheme) -> some View {
        modifier(GlassPanelRimModifier(cornerRadius: cornerRadius, role: role, scheme: scheme))
    }
}

/// Subtle, theme-derived recessed ambient backdrop behind the iPad tiled canvas
/// and floating Liquid Glass sidebar (`docs/IOS-042-liquid-glass-panels.md`).
/// Gives floating Liquid Glass surfaces gentle luminance variation to refract
/// while keeping terminal contrast untouched; collapses to a flat wash when
/// Reduce Transparency is enabled.
struct CanvasAmbienceBackground: View {
    let base: Color
    let isLight: Bool

    @Environment(\.accessibilityReduceTransparency) private var reduceTransparency

    var body: some View {
        ZStack {
            base
            (isLight ? Color.black.opacity(0.055) : Color.white.opacity(0.038))
            if !reduceTransparency {
                RadialGradient(
                    colors: [
                        (isLight ? Color.white.opacity(0.28) : Color.white.opacity(0.055)),
                        Color.clear,
                    ],
                    center: .topLeading,
                    startRadius: 20,
                    endRadius: 680
                )
                LinearGradient(
                    colors: [
                        Color.clear,
                        (isLight ? Color.black.opacity(0.035) : Color.black.opacity(0.16)),
                    ],
                    startPoint: .top,
                    endPoint: .bottom
                )
            }
        }
        .ignoresSafeArea()
    }
}
