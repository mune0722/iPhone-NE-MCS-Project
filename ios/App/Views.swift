import Charts
import SwiftUI
import UIKit

@main
struct NEServerApp: App {
    @StateObject private var model = ServerModel()

    var body: some Scene {
        WindowGroup {
            TabView {
                DashboardView().tabItem { Label("ダッシュボード", systemImage: "gauge.with.dots.needle.67percent") }
                LogView().tabItem { Label("ログ", systemImage: "text.alignleft") }
                InfoView().tabItem { Label("情報", systemImage: "info.circle") }
            }
            .tint(Theme.accent)
            .environmentObject(model)
        }
    }
}

// MARK: - ダッシュボード

struct DashboardView: View {
    @EnvironmentObject var m: ServerModel

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(spacing: 14) {
                    header
                    if let e = m.error {
                        Text(e).font(.footnote).foregroundStyle(Theme.bad)
                            .frame(maxWidth: .infinity, alignment: .leading)
                    }
                    addressCard
                    neCard
                    tickCard
                    kpis
                    chartCard
                    engineCard
                    deviceCard
                    worldCard
                    playersCard
                }
                .padding(.horizontal, 16)
                .padding(.bottom, 24)
            }
            .background(Color(.systemGroupedBackground))
            .navigationTitle("NE CraftServer")
        }
    }

    private var header: some View {
        HStack(spacing: 12) {
            VStack(alignment: .leading, spacing: 4) {
                HStack(spacing: 6) {
                    Circle().fill(m.stats.running ? Theme.ok : Color.secondary).frame(width: 8, height: 8)
                    Text(m.stats.running ? "稼働中" : "停止中").font(.subheadline.weight(.medium))
                }
                Text("Minecraft Java 版 \(m.stats.version.isEmpty ? "26.3" : m.stats.version)")
                    .font(.caption).foregroundStyle(.secondary)
            }
            Spacer()
            Button(action: m.toggle) {
                Text(m.stats.running ? "停止" : "起動")
                    .font(.headline)
                    .padding(.horizontal, 22).padding(.vertical, 10)
                    .background(Capsule().fill(m.stats.running ? Color.primary.opacity(0.08) : Theme.accent))
                    .foregroundStyle(m.stats.running ? Color.primary : Color.white)
            }
        }
        .padding(.top, 4)
    }

    private var addressCard: some View {
        Card(title: "接続先", subtitle: "同じネットワークの PC から") {
            if m.addresses.isEmpty {
                Text("Wi-Fi に接続してください").font(.subheadline).foregroundStyle(.secondary)
            }
            ForEach(m.addresses, id: \.self) { ip in
                HStack {
                    Text(verbatim: "\(ip):\(m.stats.port)") // 数値の桁区切り(25,565)を付けない
                        .font(.system(.title3, design: .monospaced).weight(.medium))
                    Spacer()
                    Button {
                        UIPasteboard.general.string = "\(ip):\(m.stats.port)"
                    } label: {
                        Image(systemName: "doc.on.doc")
                    }
                }
            }
            Text("マルチプレイ → サーバーアドレスを直接入力 に貼り付けてください。")
                .font(.caption).foregroundStyle(.secondary)
        }
    }

    private var neCard: some View {
        let p = m.plan
        let frac = p.total > 0 ? Double(p.neuralEngine) / Double(p.total) : 0
        return Card(title: "Neural Engine の担当", subtitle: m.engineChoice.rawValue) {
            HStack(spacing: 18) {
                ZStack {
                    Ring(fraction: frac, color: Theme.ne)
                    VStack(spacing: 0) {
                        Text(p.available ? "\(Int((frac * 100).rounded()))%" : "–")
                            .font(.system(.title, design: .rounded).weight(.bold)).monospacedDigit()
                        Text("演算").font(.caption2).foregroundStyle(.secondary)
                    }
                }
                .frame(width: 104, height: 104)
                VStack(alignment: .leading, spacing: 6) {
                    Row(label: "全演算", value: "\(p.total)")
                    Row(label: "Neural Engine", value: "\(p.neuralEngine)", tint: Theme.ne)
                    Row(label: "GPU", value: "\(p.gpu)", tint: Theme.gpu)
                    Row(label: "CPU", value: "\(p.cpu)", tint: Theme.cpu)
                    if p.available {
                        Row(label: "推定コストの NE 割合", value: "\(Int((p.neCost * 100).rounded()))%")
                    }
                }
            }
            if !p.note.isEmpty {
                Text(p.note).font(.caption).foregroundStyle(.secondary)
            }
            Text("Core ML の実行計画から、どの演算がどこで動く予定かを数えています(定数は除く)。")
                .font(.caption2).foregroundStyle(.tertiary)
        }
    }

    private var tickCard: some View {
        let s = m.stats
        let isCore = !s.engine_is_cpu
        let bridge = max(0, s.engine_ms - (isCore ? (m.convertInMs + m.predictMs + m.convertOutMs) : s.engine_ms))
        let other = max(0, s.mspt - s.engine_ms - s.send_ms)
        var parts: [StackedBar.Part] = []
        if isCore {
            parts = [
                .init(label: "NE 推論", value: m.predictMs, color: Theme.ne),
                .init(label: "入力の変換", value: m.convertInMs, color: Theme.ne.opacity(0.45)),
                .init(label: "出力の変換", value: m.convertOutMs, color: Theme.ne.opacity(0.25)),
                .init(label: "Go↔Swift", value: bridge, color: Theme.gpu),
            ]
        } else {
            parts = [.init(label: "CPU 計算", value: s.engine_ms, color: Theme.cpu)]
        }
        parts += [
            .init(label: "差分の送信", value: s.send_ms, color: Theme.net),
            .init(label: "その他", value: other, color: Theme.other),
        ]
        return Card(title: "1 tick の内訳", subtitle: "平均 \(fmt(s.mspt, 2))ms / 上限 50ms") {
            StackedBar(parts: parts)
            Row(label: "tick 時間のうちエンジンの割合", value: "\(Int((s.engine_share * 100).rounded()))%")
        }
    }

    private var kpis: some View {
        let s = m.stats
        return Card(title: "パフォーマンス") {
            Grid(horizontalSpacing: 12, verticalSpacing: 14) {
                GridRow {
                    Metric(label: "TPS", value: fmt(s.tps), tint: s.tps >= 19.5 ? .primary : Theme.warn)
                    Metric(label: "MSPT", value: fmt(s.mspt, 2), unit: "ms")
                }
                GridRow {
                    Metric(label: "エンジン", value: fmt(s.engine_ms, 2), unit: "ms", tint: Theme.ne)
                    Metric(label: "計算セル", value: compact(s.cells_per_sec), unit: "/秒")
                }
            }
            Row(label: "1 バッチの形", value: m.shape.map(String.init).joined(separator: "×"))
            Row(label: "エンジン最大", value: "\(fmt(s.engine_ms_max, 2))ms")
            Row(label: "tick", value: "\(s.tick)")
        }
    }

    private var chartCard: some View {
        let e = m.stats.history_engine_ms ?? []
        let t = m.stats.history_mspt ?? []
        return Card(title: "推移", subtitle: "直近 5 秒") {
            Chart {
                ForEach(Array(t.enumerated()), id: \.offset) { i, v in
                    LineMark(x: .value("tick", i), y: .value("ms", v), series: .value("系列", "MSPT"))
                        .foregroundStyle(Color.secondary)
                        .interpolationMethod(.monotone)
                }
                ForEach(Array(e.enumerated()), id: \.offset) { i, v in
                    AreaMark(x: .value("tick", i), y: .value("ms", v), series: .value("系列", "エンジン"))
                        .foregroundStyle(Theme.ne.opacity(0.18))
                        .interpolationMethod(.monotone)
                    LineMark(x: .value("tick", i), y: .value("ms", v), series: .value("系列", "エンジン"))
                        .foregroundStyle(Theme.ne)
                        .interpolationMethod(.monotone)
                }
            }
            .chartXAxis(.hidden)
            .chartYAxisLabel("ms")
            .frame(height: 140)
            HStack(spacing: 14) {
                Label("エンジン", systemImage: "circle.fill").foregroundStyle(Theme.ne)
                Label("MSPT", systemImage: "circle.fill").foregroundStyle(.secondary)
            }
            .font(.caption)
        }
    }

    private var engineCard: some View {
        let s = m.stats
        return Card(title: "計算エンジン", subtitle: s.engine) {
            Picker("エンジン", selection: $m.engineChoice) {
                ForEach(EngineChoice.allCases) { Text($0.rawValue).tag($0) }
            }
            .pickerStyle(.menu)
            .onChange(of: m.engineChoice) { _ in m.applyEngine() }
            Toggle("CPU (Go) と比較する", isOn: $m.compare)
                .onChange(of: m.compare) { _ in m.applyEngine() }
                .disabled(m.engineChoice == .goCPU)
            if s.compare && s.compare_runs > 0 {
                let ratio = s.engine_ms > 0 ? s.compare_cpu_ms / s.engine_ms : 0
                Row(label: "CPU (Go)", value: "\(fmt(s.compare_cpu_ms, 2))ms", tint: Theme.cpu)
                Row(label: "今のエンジン", value: "\(fmt(s.engine_ms, 2))ms", tint: Theme.ne)
                Row(label: "速度比", value: ratio >= 1 ? "\(fmt(ratio, 2))倍 速い" : "\(fmt(1 / max(ratio, 0.0001), 2))倍 遅い")
                Row(label: "結果の不一致", value: s.compare_mismatch == 0 ? "なし(\(s.compare_runs) 回)" : "\(s.compare_mismatch) セル",
                    tint: s.compare_mismatch == 0 ? Theme.ok : Theme.bad)
            }
        }
    }

    private var deviceCard: some View {
        let d = m.device
        let thermalColor: Color = [Theme.ok, Theme.warn, Theme.bad, Theme.bad][max(0, min(3, d.thermal))]
        return Card(title: "端末") {
            Grid(horizontalSpacing: 12, verticalSpacing: 14) {
                GridRow {
                    Metric(label: "発熱", value: DeviceMetrics.thermalLabel(d.thermal), tint: thermalColor)
                    Metric(label: "CPU", value: fmt(d.cpuPercent, 0), unit: "%")
                }
                GridRow {
                    Metric(label: "メモリ", value: fmt(d.memoryMB, 0), unit: "MB")
                    Metric(label: "バッテリー", value: d.battery < 0 ? "–" : "\(Int(d.battery * 100))", unit: d.charging ? "% 充電中" : "%")
                }
            }
            Text("iOS には Neural Engine の使用率を取る公開 API がないため、演算の割り当てと処理時間で示しています。CPU はアプリ全体の合計(100% = 1 コア分)。")
                .font(.caption2).foregroundStyle(.tertiary)
        }
    }

    private var worldCard: some View {
        let s = m.stats
        return Card(title: "ワールドと光(区画バッチ)") {
            Row(label: "メモリにあるチャンク", value: "\(s.loaded_chunks)")
            Row(label: "生成 / 保存から読み込み", value: "\(s.generated_chunks) / \(s.read_chunks)")
            Row(label: "送ったチャンク", value: "\(s.chunks_sent)(1個 \(fmt(s.chunk_ms, 2))ms)")
            Row(label: "この tick に光を計算した区画", value: "\(s.light_sections)(\(s.light_batches) バッチ × \(s.light_batch_size))")
            Row(label: "光の計算待ちの区画", value: "\(s.light_pending)", tint: s.light_pending > 0 ? Theme.warn : .primary)
            Row(label: "プレイヤーの編集", value: "\(s.edits_total) 回")
            Text("16×16×16 の区画にふち1ブロックを付けた 18×18×18 を、まとめて1回の NE 呼び出しで計算しています。")
                .font(.caption2).foregroundStyle(.tertiary)
        }
    }

    private var playersCard: some View {
        let ps = m.stats.players ?? []
        return Card(title: "プレイヤー", subtitle: "\(ps.count) 人") {
            if ps.isEmpty {
                Text("まだ誰も接続していません").font(.subheadline).foregroundStyle(.secondary)
            }
            ForEach(ps) { p in
                HStack {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(p.name).font(.subheadline.weight(.medium))
                        Text(p.addr).font(.caption).foregroundStyle(.secondary)
                    }
                    Spacer()
                    VStack(alignment: .trailing, spacing: 2) {
                        Text(String(format: "%.0f, %.0f, %.0f", p.x, p.y, p.z)).font(.caption).monospacedDigit()
                        Text(verbatim: "\(p.ping)ms").font(.caption).foregroundStyle(.secondary).monospacedDigit()
                    }
                }
            }
        }
    }
}

// MARK: - ログ

struct LogView: View {
    @EnvironmentObject var m: ServerModel
    @State private var warnOnly = false
    @State private var follow = true
    @State private var command = ""

    private var lines: [LogLine] {
        warnOnly ? m.logs.filter { $0.lv != "INFO" } : m.logs
    }

    var body: some View {
        NavigationStack {
            ScrollViewReader { proxy in
                List(lines) { l in
                    VStack(alignment: .leading, spacing: 3) {
                        HStack(spacing: 6) {
                            Text(time(l.t)).foregroundStyle(.secondary)
                            Text(l.lv).foregroundStyle(color(l.lv)).fontWeight(.semibold)
                        }
                        .font(.system(.caption2, design: .monospaced))
                        Text(l.msg).font(.system(.footnote, design: .monospaced)).textSelection(.enabled)
                    }
                    .id(l.seq)
                    .listRowBackground(Color(.secondarySystemGroupedBackground))
                }
                .listStyle(.plain)
                .onChange(of: m.logs.count) { _ in
                    if follow, let last = lines.last { withAnimation { proxy.scrollTo(last.seq, anchor: .bottom) } }
                }
            }
            .safeAreaInset(edge: .bottom) {
                HStack(spacing: 8) {
                    Image(systemName: "chevron.right").foregroundStyle(.secondary)
                    TextField("コマンド(例: op 名前、time set day)", text: $command)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .font(.system(.footnote, design: .monospaced))
                        .submitLabel(.send)
                        .onSubmit(send)
                    Button("実行", action: send).disabled(command.trimmingCharacters(in: .whitespaces).isEmpty)
                }
                .padding(10)
                .background(.bar)
            }
            .navigationTitle("サーバーログ")
            .toolbar {
                ToolbarItemGroup(placement: .topBarTrailing) {
                    Menu {
                        Toggle("警告とエラーだけ", isOn: $warnOnly)
                        Toggle("最新を追いかける", isOn: $follow)
                        Button("すべてコピー") {
                            UIPasteboard.general.string = m.logs.map { "\(time($0.t)) [\($0.lv)] \($0.msg)" }.joined(separator: "\n")
                        }
                    } label: { Image(systemName: "line.3.horizontal.decrease.circle") }
                }
            }
        }
    }

    private func send() {
        let c = command.trimmingCharacters(in: .whitespaces)
        guard !c.isEmpty else { return }
        m.console(c)
        command = ""
        follow = true
    }

    private func time(_ ms: Int64) -> String {
        let f = DateFormatter()
        f.dateFormat = "HH:mm:ss"
        return f.string(from: Date(timeIntervalSince1970: Double(ms) / 1000))
    }

    private func color(_ lv: String) -> Color {
        switch lv {
        case "ERROR": return Theme.bad
        case "WARN": return Theme.warn
        default: return Theme.accent
        }
    }
}

// MARK: - 情報

struct InfoView: View {
    @EnvironmentObject var m: ServerModel

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(spacing: 14) {
                    Card(title: "つなぎ方") {
                        Text("1. このアプリで「起動」を押す\n2. PC の Minecraft Java 版 26.3 で「マルチプレイ」→「サーバーアドレスを直接入力」\n3. ダッシュボードの接続先を入力\n\nアプリを閉じたり画面を消したりするとサーバーが止まります。")
                            .font(.subheadline)
                    }
                    Card(title: "Neural Engine がやっていること") {
                        Text("変化があった 16×16×16 の区画に、周り1ブロックのふちを付けて、\(m.shape.first ?? 32) 個ずつまとめて Core ML のモデルで光(ブロックの光・空の光)を計算しています。区画の境目を越える光は、次の tick で隣の区画に伝わります。計算に使う値(発光・減衰・空の光を通すか)はバニラ 26.3 のものです。")
                            .font(.subheadline)
                    }
                    Card(title: "コマンド(ゲーム内)") {
                        Text("/engine npu | cpu\n/compare on | off\n/stats")
                            .font(.system(.subheadline, design: .monospaced))
                    }
                }
                .padding(16)
            }
            .background(Color(.systemGroupedBackground))
            .navigationTitle("情報")
        }
    }
}
