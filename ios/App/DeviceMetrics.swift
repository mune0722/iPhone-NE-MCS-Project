import Darwin
import Foundation
import UIKit

/// 端末の状態(発熱・CPU・メモリ・バッテリー)。
final class DeviceMetrics {
    struct Snapshot {
        var thermal = 0          // 0=正常 1=やや高い 2=高い 3=危険
        var cpuPercent = 0.0     // アプリ全体(全コア合計、100% = 1コア分)
        var memoryMB = 0.0
        var battery = -1.0
        var charging = false
        var threads = 0
    }

    init() {
        UIDevice.current.isBatteryMonitoringEnabled = true
    }

    func snapshot() -> Snapshot {
        var s = Snapshot()
        switch ProcessInfo.processInfo.thermalState {
        case .nominal: s.thermal = 0
        case .fair: s.thermal = 1
        case .serious: s.thermal = 2
        case .critical: s.thermal = 3
        @unknown default: s.thermal = 0
        }
        (s.cpuPercent, s.threads) = Self.cpuUsage()
        s.memoryMB = Self.memoryFootprintMB()
        s.battery = Double(UIDevice.current.batteryLevel)
        s.charging = [.charging, .full].contains(UIDevice.current.batteryState)
        return s
    }

    static func thermalLabel(_ t: Int) -> String {
        ["正常", "やや高い", "高い", "危険"][max(0, min(3, t))]
    }

    private static func cpuUsage() -> (Double, Int) {
        var threads: thread_act_array_t?
        var count: mach_msg_type_number_t = 0
        guard task_threads(mach_task_self_, &threads, &count) == KERN_SUCCESS, let threads else { return (0, 0) }
        var total = 0.0
        for i in 0..<Int(count) {
            var info = thread_basic_info()
            var n = mach_msg_type_number_t(MemoryLayout<thread_basic_info>.size / MemoryLayout<integer_t>.size)
            let kr = withUnsafeMutablePointer(to: &info) {
                $0.withMemoryRebound(to: integer_t.self, capacity: Int(n)) {
                    thread_info(threads[i], thread_flavor_t(THREAD_BASIC_INFO), $0, &n)
                }
            }
            if kr == KERN_SUCCESS && info.flags & TH_FLAGS_IDLE == 0 {
                total += Double(info.cpu_usage) / Double(TH_USAGE_SCALE) * 100
            }
        }
        vm_deallocate(mach_task_self_, vm_address_t(UInt(bitPattern: threads)), vm_size_t(Int(count) * MemoryLayout<thread_t>.stride))
        return (total, Int(count))
    }

    private static func memoryFootprintMB() -> Double {
        var info = task_vm_info_data_t()
        var n = mach_msg_type_number_t(MemoryLayout<task_vm_info_data_t>.size / MemoryLayout<integer_t>.size)
        let kr = withUnsafeMutablePointer(to: &info) {
            $0.withMemoryRebound(to: integer_t.self, capacity: Int(n)) {
                task_info(mach_task_self_, task_flavor_t(TASK_VM_INFO), $0, &n)
            }
        }
        return kr == KERN_SUCCESS ? Double(info.phys_footprint) / 1_048_576 : 0
    }
}
