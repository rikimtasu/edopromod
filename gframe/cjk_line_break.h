#ifndef CJK_LINE_BREAK_H
#define CJK_LINE_BREAK_H

#include <cstdint>

namespace ygo {
namespace cjk {

// Decode a UTF-16 or UTF-32 codepoint at index `i`, advancing `step` by 1 or 2.
inline char32_t DecodeCodepoint(const wchar_t* s, size_t len, size_t i, size_t& step) {
	step = 1;
	if(i >= len) return 0;
	const auto c = static_cast<uint32_t>(s[i]);
	if constexpr(sizeof(wchar_t) == 2) {
		if(c >= 0xD800u && c <= 0xDBFFu && (i + 1) < len) {
			const auto low = static_cast<uint32_t>(s[i + 1]);
			if(low >= 0xDC00u && low <= 0xDFFFu) {
				step = 2;
				return 0x10000u + (((c - 0xD800u) << 10) | (low - 0xDC00u));
			}
		}
	}
	return static_cast<char32_t>(c);
}

// UAX #14 ID / CJ / CJK ranges where character-level line breaks are permitted.
inline bool IsCJKBreakable(char32_t cp) {
	return (cp >= 0x2460 && cp <= 0x24FF) || // Circled numbers ①-⑳
		   (cp >= 0x3000 && cp <= 0x303F) || // CJK Symbols & Punctuation
		   (cp >= 0x3040 && cp <= 0x309F) || // Hiragana
		   (cp >= 0x30A0 && cp <= 0x30FF) || // Katakana
		   (cp >= 0x31F0 && cp <= 0x31FF) || // Katakana Phonetic Extensions
		   (cp >= 0x3400 && cp <= 0x4DBF) || // CJK Extension A
		   (cp >= 0x4E00 && cp <= 0x9FFF) || // CJK Unified Ideographs
		   (cp >= 0xF900 && cp <= 0xFAFF) || // CJK Compatibility Ideographs
		   (cp >= 0xFF00 && cp <= 0xFFEF) || // Halfwidth & Fullwidth Forms
		   (cp >= 0x20000 && cp <= 0x2FA1F); // CJK Extensions B-F
}

// Kinsoku Shori: characters forbidden at the start of a line (gyoto kinsoku).
inline bool IsKinsokuLineStartForbidden(char32_t cp) {
	switch(cp) {
	case 0x3001: // 、
	case 0x3002: // 。
	case 0x3009: // 〉
	case 0x300B: // 》
	case 0x300D: // 」
	case 0x300F: // 』
	case 0x3011: // 】
	case 0x3015: // 〕
	case 0x30FB: // ・
	case 0x30FC: // ー
	case 0xFF01: // ！
	case 0xFF09: // ）
	case 0xFF0C: // ，
	case 0xFF0E: // ．
	case 0xFF1A: // ：
	case 0xFF1B: // ；
	case 0xFF1F: // ？
	case 0xFF3D: // ］
	case 0xFF5D: // ｝
	case 0x3041: case 0x3043: case 0x3045: case 0x3047: case 0x3049: // ぁぃぅぇぉ
	case 0x3063: case 0x3083: case 0x3085: case 0x3087: case 0x308E: // っゃゅょゎ
	case 0x30A1: case 0x30A3: case 0x30A5: case 0x30A7: case 0x30A9: // ァィゥェォ
	case 0x30C3: case 0x30E3: case 0x30E5: case 0x30E7: case 0x30EE: // ッャュョヮ
		return true;
	default:
		return false;
	}
}

// Kinsoku Shori: characters forbidden at the end of a line (gyomatsu kinsoku).
inline bool IsKinsokuLineEndForbidden(char32_t cp) {
	switch(cp) {
	case 0x3008: // 〈
	case 0x300A: // 《
	case 0x300C: // 「
	case 0x300E: // 『
	case 0x3010: // 【
	case 0x3014: // 〔
	case 0xFF08: // （
	case 0xFF3B: // ［
	case 0xFF5B: // ｛
		return true;
	default:
		return false;
	}
}

// Returns true if UAX #14 + Kinsoku Shori permits a line break between `prev` and `next`.
inline bool CanBreakBetween(char32_t prev, char32_t next) {
	if(prev == 0 || next == 0)
		return false;
	if(IsKinsokuLineEndForbidden(prev))
		return false;
	if(IsKinsokuLineStartForbidden(next))
		return false;
	if(prev == U' ' || prev == U'\t' || prev == 0x3000)
		return true;
	return IsCJKBreakable(prev) || IsCJKBreakable(next);
}

} // namespace cjk
} // namespace ygo

#endif // CJK_LINE_BREAK_H
