import CoreGraphics
let pid = Int32(CommandLine.arguments[1])!
let list = CGWindowListCopyWindowInfo([.optionOnScreenOnly], kCGNullWindowID) as! [[String: Any]]
for w in list where (w[kCGWindowOwnerPID as String] as? Int32) == pid {
    let b = w[kCGWindowBounds as String] as? [String: Any] ?? [:]
    print(w[kCGWindowNumber as String]!, Int((b["X"] as? Double) ?? 0), Int((b["Y"] as? Double) ?? 0), Int((b["Width"] as? Double) ?? 0), Int((b["Height"] as? Double) ?? 0), w[kCGWindowLayer as String]!)
}
