import CoreML
import Foundation
import Mcs
import SwiftUI
import UIKit

struct PlayerInfo: Decodable, Identifiable {
    var id: String { name }
    let name: String
    let addr: String
    let x: Double
    let y: Double
    let z: Double
    let ping: Int
}

struct ServerStats: Decodable {
    var running = false
    var port = 25565
    var version = ""
    var tick: Int64 = 0
    var tps = 0.0
    var mspt = 0.0
    var engine = ""
    var engine_is_cpu = false
    var engine_ms = 0.0
    var engine_ms_max = 0.0
    var send_ms = 0.0
    var engine_share = 0.0
    var cells = 0
    var cells_per_sec = 0.0
    var changes_per_sec = 0.0
    var edits_total: Int64 = 0
    var compare = false
    var compare_cpu_ms = 0.0
    var compare_mismatch = 0
    var compare_runs: Int64 = 0
    var history_engine_ms: [Double]? = []
    var history_mspt: [Double]? = []
    var lit_lamps = 0
    var powered_dust = 0
    var water_cells = 0
    var path_cells = 0
    var players: [PlayerInfo]? = []
    var loaded_chunks = 0
    var generated_chunks: Int64 = 0
    var read_chunks: Int64 = 0
    var chunks_sent: Int64 = 0
    var chunk_ms = 0.0
    var light_sections = 0
    var light_pending = 0
    var light_batches = 0
    var light_batch_size = 0
}

struct LogLine: Decodable, Identifiable {
    var id: Int64 { seq }
    let seq: Int64
    let t: Int64
    let lv: String
    let msg: String
}

enum EngineChoice: String, CaseIterable, Identifiable {
    case neuralEngine = "Neural Engine"
    case gpu = "GPU"
    case coreMLCPU = "CPU (Core ML)"
    case goCPU = "CPU (Go)"
    var id: String { rawValue }
    var units: MLComputeUnits? {
        switch self {
        case .neuralEngine: return .cpuAndNeuralEngine
        case .gpu: return .cpuAndGPU
        case .coreMLCPU: return .cpuOnly
        case .goCPU: return nil
        }
    }
}

@MainActor
final class ServerModel: ObservableObject {
    @Published var stats = ServerStats()
    @Published var logs: [LogLine] = []
    @Published var device = DeviceMetrics.Snapshot()
    @Published var plan = ComputePlanSummary()
    @Published var engineChoice: EngineChoice = .neuralEngine
    @Published var compare = false
    @Published var error: String?
    @Published var addresses: [String] = []
    @Published var convertInMs = 0.0
    @Published var predictMs = 0.0
    @Published var convertOutMs = 0.0
    @Published var thermalHistory: [Int] = []

    let engine: NPUEngine
    private var server: MobileServer?
    private var lastSeq: Int64 = 0
    private var timer: Timer?
    private let metrics = DeviceMetrics()

    var running: Bool { server?.running() ?? false }

    /// ワールドの保存先(アプリの書類フォルダの world。バニラと同じ Anvil 形式)
    static var worldDir: String {
        let docs = FileManager.default.urls(for: .documentDirectory, in: .userDomainMask)[0]
        return docs.appendingPathComponent("world").path
    }
    let shape: [Int]

    init() {
        engine = NPUEngine()
        shape = engine.shape
        server = MobileNewServer(25565, ServerModel.worldDir, engine)
        refreshAddresses()
        Task { await reloadPlan() }
        timer = Timer.scheduledTimer(withTimeInterval: 0.5, repeats: true) { [weak self] _ in
            Task { @MainActor in self?.poll() }
        }
    }

    func toggle() {
        guard let server else { return }
        if server.running() {
            server.stop()
            UIApplication.shared.isIdleTimerDisabled = false
        } else {
            do {
                try server.start()
                UIApplication.shared.isIdleTimerDisabled = true
                error = nil
            } catch {
                self.error = error.localizedDescription
            }
        }
        refreshAddresses()
        poll()
    }

    /// サーバーのコンソールでコマンドを実行する(結果はログに出る)
    func console(_ cmd: String) {
        server?.console(cmd)
    }

    func applyEngine() {
        if let units = engineChoice.units {
            engine.load(units: units)
            server?.setMode(false, compare: compare)
        } else {
            server?.setMode(true, compare: false)
        }
        Task { await reloadPlan() }
    }

    func reloadPlan() async {
        let units = engineChoice.units ?? .cpuAndNeuralEngine
        plan = await ComputePlanReader.read(url: engine.modelURL, units: units)
    }

    func refreshAddresses() {
        addresses = MobileLocalIPs().split(separator: ",").map(String.init)
    }

    private func poll() {
        guard let server else { return }
        if let d = server.stats().data(using: .utf8), let s = try? JSONDecoder().decode(ServerStats.self, from: d) {
            stats = s
        }
        if let d = server.logs(lastSeq).data(using: .utf8), let l = try? JSONDecoder().decode([LogLine].self, from: d), !l.isEmpty {
            logs.append(contentsOf: l)
            if logs.count > 1500 { logs.removeFirst(logs.count - 1500) }
            lastSeq = l.last!.seq
        }
        device = metrics.snapshot()
        thermalHistory.append(device.thermal)
        if thermalHistory.count > 120 { thermalHistory.removeFirst() }
        convertInMs = engine.lastConvertInMs
        predictMs = engine.lastPredictMs
        convertOutMs = engine.lastConvertOutMs
    }
}
