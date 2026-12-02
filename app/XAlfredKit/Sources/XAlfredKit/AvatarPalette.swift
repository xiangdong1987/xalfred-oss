import Foundation

/// 连接器首字母头像：手机和手表共用同一色板与算法，
/// 同一连接器在各端颜色与字母一致。
public enum AvatarPalette {
    public static let hexColors: [UInt32] = [
        0xE53935, 0xD81B60, 0x8E24AA, 0x5E35B1, 0x3949AB,
        0x1E88E5, 0x00897B, 0x43A047, 0xF4511E, 0x6D4C41,
    ]

    /// UTF-16 code unit 求和后对色板长度取模；空名称取 0。
    public static func colorIndex(for name: String) -> Int {
        guard !name.isEmpty else { return 0 }
        return name.utf16.reduce(0) { $0 + Int($1) } % hexColors.count
    }

    /// trim 后首字符大写；空名称为 "?"。
    public static func letter(for name: String) -> String {
        let trimmed = name.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let first = trimmed.first else { return "?" }
        return String(first).uppercased()
    }

    public static func rgb(for name: String) -> (r: Double, g: Double, b: Double) {
        let hex = hexColors[colorIndex(for: name)]
        return (Double((hex >> 16) & 0xFF) / 255, Double((hex >> 8) & 0xFF) / 255, Double(hex & 0xFF) / 255)
    }
}
