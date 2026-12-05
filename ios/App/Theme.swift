import SwiftUI

/// 見た目の共通部品。マイクラっぽさは出さず、落ち着いた配色(ライト/ダーク両対応)。
enum Theme {
    static let accent = Color(red: 0.33, green: 0.40, blue: 0.92)
    static let ne = Color(red: 0.33, green: 0.40, blue: 0.92)      // Neural Engine
    static let gpu = Color(red: 0.20, green: 0.66, blue: 0.62)
    static let cpu = Color(red: 0.93, green: 0.58, blue: 0.24)
    static let net = Color(red: 0.62, green: 0.45, blue: 0.86)
    static let other = Color.secondary.opacity(0.35)
    static let ok = Color(red: 0.20, green: 0.70, blue: 0.45)
    static let warn = Color(red: 0.95, green: 0.65, blue: 0.20)
    static let bad = Color(red: 0.90, green: 0.30, blue: 0.30)
}

struct Card<Content: View>: View {
    let title: String
    var subtitle: String? = nil
    @ViewBuilder var content: Content

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(alignment: .firstTextBaseline) {
                Text(title)
                    .font(.footnote.weight(.semibold))
                    .foregroundStyle(.secondary)
                    .textCase(.uppercase)
                    .tracking(0.6)
                Spacer()
                if let subtitle {
                    Text(subtitle).font(.caption).foregroundStyle(.tertiary)
                }
            }
            content
        }
        .padding(16)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(
            RoundedRectangle(cornerRadius: 18, style: .continuous)
                .fill(Color(.secondarySystemGroupedBackground))
        )
        .overlay(
            RoundedRectangle(cornerRadius: 18, style: .continuous)
                .strokeBorder(Color.primary.opacity(0.06), lineWidth: 1)
        )
    }
}

struct Metric: View {
    let label: String
    let value: String
    var unit: String = ""
    var tint: Color = .primary

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(label).font(.caption).foregroundStyle(.secondary)
            HStack(alignment: .firstTextBaseline, spacing: 3) {
                Text(value)
                    .font(.system(.title2, design: .rounded).weight(.semibold))
                    .monospacedDigit()
                    .foregroundStyle(tint)
                if !unit.isEmpty {
                    Text(unit).font(.caption).foregroundStyle(.secondary)
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

struct Row: View {
    let label: String
    let value: String
    var tint: Color = .primary

    var body: some View {
        HStack {
            Text(label).foregroundStyle(.secondary)
            Spacer()
            Text(value).monospacedDigit().foregroundStyle(tint)
        }
        .font(.subheadline)
    }
}

struct Ring: View {
    let fraction: Double
    let color: Color
    var lineWidth: CGFloat = 12

    var body: some View {
        ZStack {
            Circle().stroke(Color.primary.opacity(0.08), lineWidth: lineWidth)
            Circle()
                .trim(from: 0, to: max(0.001, min(1, fraction)))
                .stroke(color, style: StrokeStyle(lineWidth: lineWidth, lineCap: .round))
                .rotationEffect(.degrees(-90))
                .animation(.easeOut(duration: 0.4), value: fraction)
        }
    }
}

/// 横に積んだ割合バー。
struct StackedBar: View {
    struct Part: Identifiable {
        let id = UUID()
        let label: String
        let value: Double
        let color: Color
    }
    let parts: [Part]

    var body: some View {
        let total = max(parts.map(\.value).reduce(0, +), 0.0001)
        VStack(alignment: .leading, spacing: 10) {
            GeometryReader { geo in
                HStack(spacing: 2) {
                    ForEach(parts) { p in
                        RoundedRectangle(cornerRadius: 4, style: .continuous)
                            .fill(p.color)
                            .frame(width: max(0, geo.size.width * p.value / total - 2))
                    }
                }
            }
            .frame(height: 14)
            .animation(.easeOut(duration: 0.3), value: parts.map(\.value))
            LazyVGrid(columns: [GridItem(.flexible()), GridItem(.flexible())], alignment: .leading, spacing: 6) {
                ForEach(parts) { p in
                    HStack(spacing: 6) {
                        Circle().fill(p.color).frame(width: 8, height: 8)
                        Text(p.label).font(.caption).foregroundStyle(.secondary)
                        Spacer(minLength: 0)
                        Text(String(format: "%.2fms", p.value)).font(.caption).monospacedDigit()
                    }
                }
            }
        }
    }
}

func fmt(_ v: Double, _ digits: Int = 1) -> String { String(format: "%.\(digits)f", v) }

func compact(_ v: Double) -> String {
    if v >= 1_000_000 { return String(format: "%.2fM", v / 1_000_000) }
    if v >= 1_000 { return String(format: "%.1fK", v / 1_000) }
    return String(format: "%.0f", v)
}
