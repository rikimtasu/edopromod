#ifndef FONT_ENUMERATOR_H
#define FONT_ENUMERATOR_H

#include <cstdint>
#include <string>
#include <vector>
#include "text_types.h"

namespace ygo {

struct SystemFontEntry {
	std::wstring display_name;
	epro::path_string file_path;
	uint32_t face_index = 0;
	bool is_bundled = false;
};

// Enumerates bundled fonts (in `bundled_dir`) followed by native OS fonts
// via DirectWrite (Windows), Fontconfig (Linux), or CoreText (macOS).
std::vector<SystemFontEntry> EnumerateSystemFonts(epro::path_stringview bundled_dir = EPRO_TEXT("fonts"));

} // namespace ygo

#endif // FONT_ENUMERATOR_H
