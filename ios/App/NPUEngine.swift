import Accelerate
import CoreML
import Foundation
import Mcs

/// Go のサーバーから呼ばれる光の計算エンジン。Core ML(Neural Engine)で区画バッチを計算する。
final class NPUEngine: NSObject, MobileTickEngineProtocol {
    static let modelName = "Light"
    static let inputNames = ["emit", "atten", "skydown", "blk_in", "sky_in", "occx", "occy", "occz"]
    static let outputNames = ["blk_out", "sky_out"]

    private let lock = NSLock()
    private var model: MLModel?
    private var units: MLComputeUnits = .cpuAndNeuralEngine
    private var inputs: [MLMultiArray] = []
    private(set) var shape: [Int] = [32, 18, 18, 18]   // [B, Y, Z, X]
    var count: Int { shape.reduce(1, *) }

    // 計測(画面表示用)
    private(set) var lastConvertInMs = 0.0
    private(set) var lastPredictMs = 0.0
    private(set) var lastConvertOutMs = 0.0
    private(set) var calls: Int64 = 0

    let modelURL: URL?

    override init() {
        modelURL = Bundle.main.url(forResource: Self.modelName, withExtension: "mlmodelc")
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
        if let s = model?.modelDescription.inputDescriptionsByName[Self.inputNames[0]]?.multiArrayConstraint?.shape {
            shape = s.map { $0.intValue }
        }
        inputs = Self.inputNames.map { _ in
            try! MLMultiArray(shape: shape.map { NSNumber(value: $0) }, dataType: .float16)
        }
    }

    func name() -> String { "光: Core ML (\(unitsLabel))" }

    func batch() -> Int { shape[0] }

    func tick(_ data: Data?) throws -> Data {
        lock.lock(); defer { lock.unlock() }
        guard let model else {
            throw NSError(domain: "NPUEngine", code: 1, userInfo: [NSLocalizedDescriptionKey: "モデル(\(Self.modelName).mlmodelc)が読み込めていません"])
        }
        let n = count
        guard let data, data.count == n * Self.inputNames.count else {
            throw NSError(domain: "NPUEngine", code: 2, userInfo: [NSLocalizedDescriptionKey: "入力の大きさが違います"])
        }
        let t0 = CFAbsoluteTimeGetCurrent()
        var tmp = [Float](repeating: 0, count: n)
        data.withUnsafeBytes { raw in
            let src = raw.bindMemory(to: UInt8.self)
            for (k, arr) in inputs.enumerated() {
                // uint8 → float32 → float16(Accelerate でまとめて)
                vDSP_vfltu8(src.baseAddress! + k * n, 1, &tmp, 1, vDSP_Length(n))
                Self.toHalf(&tmp, arr.dataPointer, n)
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
                Self.copyOut(arr, &tmp, dst.baseAddress! + k * n, n)
            }
        }
        let t3 = CFAbsoluteTimeGetCurrent()
        lastConvertInMs = (t1 - t0) * 1000
        lastPredictMs = (t2 - t1) * 1000
        lastConvertOutMs = (t3 - t2) * 1000
        calls += 1
        return out
    }

    private static func toHalf(_ src: inout [Float], _ dst: UnsafeMutableRawPointer, _ n: Int) {
        src.withUnsafeMutableBytes { s in
            var a = vImage_Buffer(data: s.baseAddress, height: 1, width: vImagePixelCount(n), rowBytes: n * 4)
            var b = vImage_Buffer(data: dst, height: 1, width: vImagePixelCount(n), rowBytes: n * 2)
            vImageConvert_PlanarFtoPlanar16F(&a, &b, 0)
        }
    }

    /// 出力(Float16)を uint8 に。詰まった並びなら Accelerate、そうでなければ1つずつ。
    private static func copyOut(_ arr: MLMultiArray, _ tmp: inout [Float], _ dst: UnsafeMutablePointer<UInt8>, _ n: Int) {
        let shape = arr.shape.map { $0.intValue }
        let st = arr.strides.map { $0.intValue }
        var contiguous = true
        var expect = 1
        for i in stride(from: shape.count - 1, through: 0, by: -1) {
            if st[i] != expect { contiguous = false }
            expect *= shape[i]
        }
        if contiguous && arr.dataType == .float16 {
            tmp.withUnsafeMutableBytes { t in
                var a = vImage_Buffer(data: arr.dataPointer, height: 1, width: vImagePixelCount(n), rowBytes: n * 2)
                var b = vImage_Buffer(data: t.baseAddress, height: 1, width: vImagePixelCount(n), rowBytes: n * 4)
                vImageConvert_Planar16FtoPlanarF(&a, &b, 0)
            }
            // 値は 0〜15 の整数なので 0.5 足して切り捨て
            var half: Float = 0.5
            vDSP_vsadd(tmp, 1, &half, &tmp, 1, vDSP_Length(n))
            vDSP_vfixu8(tmp, 1, dst, 1, vDSP_Length(n))
            return
        }
        // 4 次元 [B, Y, Z, X] をストライドに沿って読む
        var i = 0
        for b in 0..<shape[0] { for y in 0..<shape[1] { for z in 0..<shape[2] { for x in 0..<shape[3] {
            let v = arr[[b, y, z, x] as [NSNumber]].floatValue
            dst[i] = UInt8(max(0, min(255, v.rounded())))
            i += 1
        } } } }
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
