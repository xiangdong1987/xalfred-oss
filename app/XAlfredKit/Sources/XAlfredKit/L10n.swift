import Foundation

/// Kit 内文案：key 为中文原文，翻译在 Resources/{en,zh-Hans,it}.lproj（由 app/l10n/strings.py 生成）。
func L(_ key: String) -> String {
    NSLocalizedString(key, bundle: .module, comment: "")
}
