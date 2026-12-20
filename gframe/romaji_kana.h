#ifndef ROMAJI_KANA_H
#define ROMAJI_KANA_H

#include <string>
#include <string_view>

namespace ygo {
namespace romaji {

// Normalize Katakana (30A1..30F6) to Hiragana (3041..3096) for kana-insensitive Japanese search.
inline std::wstring NormalizeKana(std::wstring_view input) {
	std::wstring out;
	out.reserve(input.size());
	for(wchar_t ch : input) {
		if(ch >= 0x30A1 && ch <= 0x30F6)
			out.push_back(static_cast<wchar_t>(ch - 0x60));
		else
			out.push_back(ch);
	}
	return out;
}

inline bool IsAsciiAlpha(wchar_t ch) {
	return (ch >= L'A' && ch <= L'Z') || (ch >= L'a' && ch <= L'z');
}

// Convert ASCII Latin romaji (case-insensitive) to Hiragana for fallback Japanese deck search.
// Returns empty string if input has no Latin letters or cannot be meaningfully converted.
inline std::wstring ToHiragana(std::wstring_view raw) {
	if(raw.empty())
		return {};
	std::string s;
	s.reserve(raw.size());
	bool has_alpha = false;
	for(wchar_t wc : raw) {
		if(wc >= L'A' && wc <= L'Z') {
			s.push_back(static_cast<char>(wc - L'A' + 'a'));
			has_alpha = true;
		} else if(wc >= L'a' && wc <= L'z') {
			s.push_back(static_cast<char>(wc));
			has_alpha = true;
		} else if(wc == L'-' || wc == L' ') {
			s.push_back(static_cast<char>(wc));
		} else {
			return {};
		}
	}
	if(!has_alpha)
		return {};

	struct Pair { const char* rom; const wchar_t* hira; };
	static constexpr Pair kTable[] = {
		// 3-char digraphs
		{"sha", L"\u3057\u3083"}, {"shi", L"\u3057"}, {"shu", L"\u3057\u3085"}, {"sho", L"\u3057\u3087"},
		{"chi", L"\u3061"}, {"cha", L"\u3061\u3083"}, {"chu", L"\u3061\u3085"}, {"cho", L"\u3061\u3087"},
		{"tsu", L"\u3064"},
		{"kya", L"\u304d\u3083"}, {"kyu", L"\u304d\u3085"}, {"kyo", L"\u304d\u3087"},
		{"gya", L"\u304e\u3083"}, {"gyu", L"\u304e\u3085"}, {"gyo", L"\u304e\u3087"},
		{"nya", L"\u306b\u3083"}, {"nyu", L"\u306b\u3085"}, {"nyo", L"\u306b\u3087"},
		{"hya", L"\u3072\u3083"}, {"hyu", L"\u3072\u3085"}, {"hyo", L"\u3072\u3087"},
		{"bya", L"\u3073\u3083"}, {"byu", L"\u3073\u3085"}, {"byo", L"\u3073\u3087"},
		{"pya", L"\u3074\u3083"}, {"pyu", L"\u3074\u3085"}, {"pyo", L"\u3074\u3087"},
		{"mya", L"\u307f\u3083"}, {"myu", L"\u307f\u3085"}, {"myo", L"\u307f\u3087"},
		{"rya", L"\u308a\u3083"}, {"ryu", L"\u308a\u3085"}, {"ryo", L"\u308a\u3087"},
		{"jya", L"\u3058\u3083"}, {"jyu", L"\u3058\u3085"}, {"jyo", L"\u3058\u3087"},
		// 2-char syllables
		{"ka", L"\u304b"}, {"ki", L"\u304d"}, {"ku", L"\u304f"}, {"ke", L"\u3051"}, {"ko", L"\u3053"},
		{"ga", L"\u304c"}, {"gi", L"\u304e"}, {"gu", L"\u3050"}, {"ge", L"\u3052"}, {"go", L"\u3054"},
		{"sa", L"\u3055"}, {"si", L"\u3057"}, {"su", L"\u3059"}, {"se", L"\u305b"}, {"so", L"\u305d"},
		{"za", L"\u3056"}, {"zi", L"\u3058"}, {"zu", L"\u305a"}, {"ze", L"\u305c"}, {"zo", L"\u305e"},
		{"ja", L"\u3058\u3083"}, {"ji", L"\u3058"}, {"ju", L"\u3058\u3085"}, {"je", L"\u3058\u3047"}, {"jo", L"\u3058\u3087"},
		{"ta", L"\u305f"}, {"ti", L"\u3061"}, {"tu", L"\u3064"}, {"te", L"\u3066"}, {"to", L"\u3068"},
		{"da", L"\u3060"}, {"di", L"\u3062"}, {"du", L"\u3065"}, {"de", L"\u3067"}, {"do", L"\u3069"},
		{"na", L"\u306a"}, {"ni", L"\u306b"}, {"nu", L"\u306c"}, {"ne", L"\u306d"}, {"no", L"\u306e"},
		{"ha", L"\u306f"}, {"hi", L"\u3072"}, {"hu", L"\u3075"}, {"fu", L"\u3075"}, {"he", L"\u3078"}, {"ho", L"\u307b"},
		{"ba", L"\u3070"}, {"bi", L"\u3073"}, {"bu", L"\u3076"}, {"be", L"\u3079"}, {"bo", L"\u307c"},
		{"pa", L"\u3071"}, {"pi", L"\u3074"}, {"pu", L"\u3077"}, {"pe", L"\u307a"}, {"po", L"\u307d"},
		{"ma", L"\u307e"}, {"mi", L"\u307f"}, {"mu", L"\u3080"}, {"me", L"\u3081"}, {"mo", L"\u3082"},
		{"ya", L"\u3084"}, {"yu", L"\u3086"}, {"yo", L"\u3088"},
		{"ra", L"\u3089"}, {"ri", L"\u308a"}, {"ru", L"\u308b"}, {"re", L"\u308c"}, {"ro", L"\u308d"},
		{"la", L"\u3089"}, {"li", L"\u308a"}, {"lu", L"\u308b"}, {"le", L"\u308c"}, {"lo", L"\u308d"},
		{"wa", L"\u308f"}, {"wi", L"\u3090"}, {"we", L"\u3091"}, {"wo", L"\u3092"},
		{"nn", L"\u3093"},
		// 1-char vowels
		{"a", L"\u3042"}, {"i", L"\u3044"}, {"u", L"\u3046"}, {"e", L"\u3048"}, {"o", L"\u304a"},
		{"-", L"\u30fc"}
	};

	std::wstring out;
	size_t i = 0;
	while(i < s.size()) {
		if(s[i] == ' ') {
			++i;
			continue;
		}
		// Sokuon (double consonant like kk, tt, pp, ss)
		if(i + 1 < s.size() && s[i] == s[i + 1] && s[i] != 'a' && s[i] != 'i' && s[i] != 'u' && s[i] != 'e' && s[i] != 'o' && s[i] != 'n' && s[i] != '-') {
			out.push_back(L'\u3063'); // っ
			++i;
			continue;
		}
		bool matched = false;
		for(const auto& entry : kTable) {
			size_t rlen = std::char_traits<char>::length(entry.rom);
			if(i + rlen <= s.size() && s.compare(i, rlen, entry.rom) == 0) {
				out.append(entry.hira);
				i += rlen;
				matched = true;
				break;
			}
		}
		if(!matched) {
			if(s[i] == 'n') {
				out.push_back(L'\u3093'); // ん
				++i;
			} else {
				return {};
			}
		}
	}
	return out;
}

} // namespace romaji
} // namespace ygo

#endif // ROMAJI_KANA_H
