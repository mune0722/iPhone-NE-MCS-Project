import CoreML
import Foundation
import Mcs

/// Go のサーバーから呼ばれる tick エンジン。Core ML(Neural Engine)で計算する。
final class NPUEngine: NSObject, MobileTickEngineProtocol {
    static let inputNames = ["block_id", "water", "crop_age", "rand", "players"]
    static let outputNames = ["block_light", "sky_light", "redstone", "lamp_lit", "water_next", "crop_next", "path_reach"]

    let shape: [Int]          // [Y, Z, X]
    var count: Int { shape[0] * shape[1] * shape[2] }

    private let lock = NSLock()
    private var model: MLModel?
    private var units: MLComputeUnits = .cpuAndNeuralEngine
    private var inputs: [MLMultiArray] = []

    // 計測(画面表示用)
    private(set) var lastConvertInMs = 0.0
    private(set) var lastPredictMs = 0.0
    private(set) var lastConvertOutMs = 0.0
    private(set) var calls: Int64 = 0

    let modelURL: URL?

    init(shape: [Int]) {
        self.shape = shape
        self.modelURL = Bundle.main.url(forResource: "Tick", withExtension: "mlmodelc")
        super.init()
        load(units: .cpuAndNeuralEngine)
    }

    var unitsLabel: String {
        switch units {
        case .cpuAndNeuralEngine: return "Neural Engine"
        case .cpuAndGPU: return "GPU"
        case .cpuOnly: return "CPU (Core ML)"
        default: return "自動"
        }
    }

    /// Core ML の実行先を切り替える(NE / GPU / CPU)。
    func load(units: MLComputeUnits) {
        lock.lock(); defer { lock.unlock() }
        self.units = units
        guard let url = modelURL else { model = nil; return }
        let cfg = MLModelConfiguration()
        cfg.computeUnits = units
        model = try? MLModel(contentsOf: url, configuration: cfg)
        let dims = [1] + shape
        inputs = Self.inputNames.map { _ in
            try! MLMultiArray(shape: dims.map { NSNumber(value: $0) }, dataType: .float16)
        }
    }

    func name() -> String { "Core ML (\(unitsLabel))" }

    func tick(_ data: Data?) throws -> Data {
        lock.lock(); defer { lock.unlock() }
        guard let model else {
            throw NSError(domain: "NPUEngine", code: 1, userInfo: [NSLocalizedDescriptionKey: "モデル(Tick.mlmodelc)が読み込めていません"])
        }
        guard let data, data.count == count * Self.inputNames.count else {
            throw NSError(domain: "NPUEngine", code: 2, userInfo: [NSLocalizedDescriptionKey: "入力の大きさが違います"])
        }
        let n = count
        let t0 = CFAbsoluteTimeGetCurrent()
        data.withUnsafeBytes { raw in
            let src = raw.bindMemory(to: UInt8.self)
            for (k, arr) in inputs.enumerated() {
                let dst = arr.dataPointer.bindMemory(to: Float16.self, capacity: n)
                let base = k * n
                for i in 0..<n { dst[i] = Float16(src[base + i]) }
            }
        }
        var dict: [String: MLFeatureValue] = [:]
        for (k, name) in Self.inputNames.enumerated() {
            dict[name] = MLFeatureValue(multiArray: inputs[k])
        }
        let provider = try MLDictionaryFeatureProvider(dictionary: dict)
        let t1 = CFAbsoluteTimeGetCurrent()
        let result = try model.prediction(from: provider)
        let t2 = CFAbsoluteTimeGetCurrent()

        var out = Data(count: n * Self.outputNames.count)
        out.withUnsafeMutableBytes { raw in
            let dst = raw.bindMemory(to: UInt8.self)
            for (k, name) in Self.outputNames.enumerated() {
                guard let arr = result.featureValue(for: name)?.multiArrayValue else { continue }
                Self.copyOut(arr, to: dst, offset: k * n, shape: shape)
            }
        }
        let t3 = CFAbsoluteTimeGetCurrent()
        lastConvertInMs = (t1 - t0) * 1000
        lastPredictMs = (t2 - t1) * 1000
        lastConvertOutMs = (t3 - t2) * 1000
        calls += 1
        return out
    }

    /// 出力(Float16、ストライドあり)を uint8 に。
    private static func copyOut(_ arr: MLMultiArray, to dst: UnsafeMutableBufferPointer<UInt8>, offset: Int, shape: [Int]) {
        let st = arr.strides.map { $0.intValue }
        let (Y, Z, X) = (shape[0], shape[1], shape[2])
        func clampByte(_ v: Float) -> UInt8 { UInt8(max(0, min(255, v.rounded()))) }
        switch arr.dataType {
        case .float16:
            let p = arr.dataPointer.bindMemory(to: Float16.self, capacity: arr.count)
            var i = offset
            for y in 0..<Y { for z in 0..<Z { for x in 0..<X {
                dst[i] = clampByte(Float(p[y * st[1] + z * st[2] + x * st[3]])); i += 1
            } } }
        case .float32:
            let p = arr.dataPointer.bindMemory(to: Float.self, capacity: arr.count)
            var i = offset
            for y in 0..<Y { for z in 0..<Z { for x in 0..<X {
                dst[i] = clampByte(p[y * st[1] + z * st[2] + x * st[3]]); i += 1
            } } }
        default:
            var i = offset
            for y in 0..<Y { for z in 0..<Z { for x in 0..<X {
                dst[i] = clampByte(arr[[0, y, z, x] as [NSNumber]].floatValue); i += 1
            } } }
        }
    }
}

/// どの演算がどこ(NE / GPU / CPU)で動く予定か。iOS 17.4 以降のみ。
struct ComputePlanSummary {
    var total = 0
    var neuralEngine = 0
    var gpu = 0
    var cpu = 0
    var unknown = 0
    var neCost = 0.0        // 推定コストのうち NE の割合
    var available = false
    var note = ""
}

enum ComputePlanReader {
    static func read(url: URL?, units: MLComputeUnits) async -> ComputePlanSummary {
        var s = ComputePlanSummary()
        guard let url else { s.note = "モデルがありません"; return s }
        if #available(iOS 17.4, *) {
            do {
                let cfg = MLModelConfiguration()
                cfg.computeUnits = units
                let plan = try await MLComputePlan.load(contentsOf: url, configuration: cfg)
                guard case let .program(program) = plan.modelStructure,
                      let main = program.functions["main"] else {
                    s.note = "モデルの構造が読めません"; return s
                }
                var costNE = 0.0, costAll = 0.0
                for op in main.block.operations {
                    // 定数は数えない(計算しないため)
                    if op.operatorName == "const" { continue }
                    s.total += 1
                    let cost = plan.estimatedCost(of: op)?.weight ?? 0
                    costAll += cost
                    switch plan.deviceUsage(for: op)?.preferred {
                    case .neuralEngine: s.neuralEngine += 1; costNE += cost
                    case .gpu: s.gpu += 1
                    case .cpu: s.cpu += 1
                    default: s.unknown += 1
                    }
                }
                s.neCost = costAll > 0 ? costNE / costAll : 0
                s.available = true
            } catch {
                s.note = "取得できませんでした: \(error.localizedDescription)"
            }
        } else {
            s.note = "iOS 17.4 以降で表示できます"
        }
        return s
    }
}
