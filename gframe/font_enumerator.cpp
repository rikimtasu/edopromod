#include "font_enumerator.h"
#include "config.h"
#include "utils.h"
#include "fmt.h"
#include <algorithm>
#include <set>

#if EDOPRO_WINDOWS
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <dwrite.h>
#elif EDOPRO_LINUX
#if defined(__has_include)
#if __has_include(<fontconfig/fontconfig.h>)
#define EDOPRO_HAS_FONTCONFIG 1
#include <fontconfig/fontconfig.h>
#endif
#endif
#elif EDOPRO_MACOS
#include <CoreFoundation/CoreFoundation.h>
#include <CoreText/CoreText.h>
#endif

namespace ygo {

namespace {

void AppendBundledFonts(epro::path_stringview bundled_dir, std::vector<SystemFontEntry>& out, std::set<std::wstring>& seen_names) {
	auto files = Utils::FindFiles(bundled_dir, { EPRO_TEXT("ttf"), EPRO_TEXT("otf"), EPRO_TEXT("ttc") });
	std::sort(files.begin(), files.end(), Utils::CompareIgnoreCase<epro::path_string>);
	for(const auto& fname : files) {
		epro::path_string full = epro::format(EPRO_TEXT("{}/{}"), bundled_dir, fname);
		std::wstring disp = Utils::ToUnicodeIfNeeded(fname);
		auto dot = disp.rfind(L'.');
		if(dot != std::wstring::npos)
			disp.erase(dot);
		std::wstring label = L"[Bundled] " + disp;
		if(seen_names.insert(label).second) {
			out.push_back(SystemFontEntry{ std::move(label), std::move(full), 0, true });
		}
	}
}

#if EDOPRO_WINDOWS
struct ComReleaser {
	template<typename T>
	void operator()(T* ptr) const {
		if(ptr) ptr->Release();
	}
};

template<typename T>
using ComPtr = std::unique_ptr<T, ComReleaser>;

static const GUID kIID_IDWriteFactory =
	{ 0xb859ee5a, 0xd838, 0x4b5b, { 0xa2, 0xe8, 0x1a, 0xdc, 0x7d, 0x93, 0xdb, 0x48 } };
static const GUID kIID_IDWriteLocalFontFileLoader =
	{ 0xb2d9f3ec, 0xc9fe, 0x4a11, { 0xa2, 0xec, 0xd8, 0x62, 0x08, 0xf7, 0xc0, 0xa2 } };

void EnumerateWindowsDirectWriteFonts(std::vector<SystemFontEntry>& out, std::set<std::wstring>& seen_names) {
	HMODULE hDWrite = LoadLibraryW(L"dwrite.dll");
	if(!hDWrite)
		return;

	using DWriteCreateFactoryFn = HRESULT(WINAPI*)(DWRITE_FACTORY_TYPE, REFIID, IUnknown**);
	auto pCreateFactory = reinterpret_cast<DWriteCreateFactoryFn>(
		reinterpret_cast<void*>(GetProcAddress(hDWrite, "DWriteCreateFactory")));
	if(!pCreateFactory) {
		FreeLibrary(hDWrite);
		return;
	}

	IUnknown* rawFactory = nullptr;
	if(FAILED(pCreateFactory(DWRITE_FACTORY_TYPE_SHARED, kIID_IDWriteFactory, &rawFactory)) || !rawFactory) {
		FreeLibrary(hDWrite);
		return;
	}
	ComPtr<IDWriteFactory> factory(static_cast<IDWriteFactory*>(rawFactory));

	IDWriteFontCollection* rawCollection = nullptr;
	if(FAILED(factory->GetSystemFontCollection(&rawCollection, FALSE)) || !rawCollection) {
		FreeLibrary(hDWrite);
		return;
	}
	ComPtr<IDWriteFontCollection> collection(rawCollection);

	std::vector<SystemFontEntry> sys_fonts;
	const UINT32 familyCount = collection->GetFontFamilyCount();
	for(UINT32 i = 0; i < familyCount; ++i) {
		IDWriteFontFamily* rawFamily = nullptr;
		if(FAILED(collection->GetFontFamily(i, &rawFamily)) || !rawFamily)
			continue;
		ComPtr<IDWriteFontFamily> family(rawFamily);

		// Family display name
		IDWriteLocalizedStrings* rawNames = nullptr;
		if(FAILED(family->GetFamilyNames(&rawNames)) || !rawNames)
			continue;
		ComPtr<IDWriteLocalizedStrings> names(rawNames);

		UINT32 nameIdx = 0;
		BOOL exists = FALSE;
		if(FAILED(names->FindLocaleName(L"en-us", &nameIdx, &exists)) || !exists)
			nameIdx = 0;

		UINT32 nameLen = 0;
		if(FAILED(names->GetStringLength(nameIdx, &nameLen)) || nameLen == 0)
			continue;
		std::wstring displayName(nameLen + 1, L'\0');
		if(FAILED(names->GetString(nameIdx, displayName.data(), nameLen + 1)))
			continue;
		displayName.resize(nameLen);

		// Pick regular font face for the family
		IDWriteFont* rawFont = nullptr;
		if(FAILED(family->GetFirstMatchingFont(DWRITE_FONT_WEIGHT_REGULAR, DWRITE_FONT_STRETCH_NORMAL, DWRITE_FONT_STYLE_NORMAL, &rawFont)) || !rawFont)
			continue;
		ComPtr<IDWriteFont> font(rawFont);
		if(font->IsSymbolFont())
			continue;

		IDWriteFontFace* rawFace = nullptr;
		if(FAILED(font->CreateFontFace(&rawFace)) || !rawFace)
			continue;
		ComPtr<IDWriteFontFace> face(rawFace);

		UINT32 fileCount = 0;
		if(FAILED(face->GetFiles(&fileCount, nullptr)) || fileCount == 0)
			continue;
		std::vector<IDWriteFontFile*> files(fileCount, nullptr);
		if(FAILED(face->GetFiles(&fileCount, files.data())) || !files[0])
			continue;
		ComPtr<IDWriteFontFile> fontFile(files[0]);
		for(UINT32 f = 1; f < fileCount; ++f) {
			if(files[f]) files[f]->Release();
		}

		const void* refKey = nullptr;
		UINT32 refKeySize = 0;
		if(FAILED(fontFile->GetReferenceKey(&refKey, &refKeySize)))
			continue;

		IDWriteFontFileLoader* rawLoader = nullptr;
		if(FAILED(fontFile->GetLoader(&rawLoader)) || !rawLoader)
			continue;
		ComPtr<IDWriteFontFileLoader> loader(rawLoader);

		IDWriteLocalFontFileLoader* rawLocalLoader = nullptr;
		if(FAILED(loader->QueryInterface(kIID_IDWriteLocalFontFileLoader, reinterpret_cast<void**>(&rawLocalLoader))) || !rawLocalLoader)
			continue;
		ComPtr<IDWriteLocalFontFileLoader> localLoader(rawLocalLoader);

		UINT32 pathLen = 0;
		if(FAILED(localLoader->GetFilePathLengthFromKey(refKey, refKeySize, &pathLen)) || pathLen == 0)
			continue;
		std::wstring filePath(pathLen + 1, L'\0');
		if(FAILED(localLoader->GetFilePathFromKey(refKey, refKeySize, filePath.data(), pathLen + 1)))
			continue;
		filePath.resize(pathLen);

		if(seen_names.insert(displayName).second) {
			sys_fonts.push_back(SystemFontEntry{
				std::move(displayName),
				Utils::ToPathString(filePath),
				static_cast<uint32_t>(face->GetIndex()),
				false
			});
		}
	}

	std::sort(sys_fonts.begin(), sys_fonts.end(), [](const SystemFontEntry& a, const SystemFontEntry& b) {
		return Utils::CompareIgnoreCase(a.display_name, b.display_name);
	});
	for(auto& e : sys_fonts)
		out.push_back(std::move(e));

	collection.reset();
	factory.reset();
	FreeLibrary(hDWrite);
}
#elif EDOPRO_LINUX
void EnumerateLinuxFonts(std::vector<SystemFontEntry>& out, std::set<std::wstring>& seen_names) {
#ifdef EDOPRO_HAS_FONTCONFIG
	FcConfig* cfg = FcInitLoadConfigAndFonts();
	if(!cfg)
		return;
	FcPattern* pat = FcPatternCreate();
	FcObjectSet* os = FcObjectSetBuild(FC_FAMILY, FC_FILE, FC_INDEX, nullptr);
	FcFontSet* fs = FcFontList(cfg, pat, os);
	std::vector<SystemFontEntry> sys_fonts;
	if(fs) {
		for(int i = 0; i < fs->nfont; ++i) {
			FcChar8* family = nullptr;
			FcChar8* file = nullptr;
			int index = 0;
			if(FcPatternGetString(fs->fonts[i], FC_FAMILY, 0, &family) == FcResultMatch &&
			   FcPatternGetString(fs->fonts[i], FC_FILE, 0, &file) == FcResultMatch) {
				FcPatternGetInteger(fs->fonts[i], FC_INDEX, 0, &index);
				std::wstring wname = Utils::ToUnicodeIfNeeded(reinterpret_cast<const char*>(family));
				if(seen_names.insert(wname).second) {
					sys_fonts.push_back(SystemFontEntry{
						std::move(wname),
						Utils::ToPathString(reinterpret_cast<const char*>(file)),
						static_cast<uint32_t>(std::max(0, index)),
						false
					});
				}
			}
		}
		FcFontSetDestroy(fs);
	}
	FcObjectSetDestroy(os);
	FcPatternDestroy(pat);
	FcConfigDestroy(cfg);
	std::sort(sys_fonts.begin(), sys_fonts.end(), [](const SystemFontEntry& a, const SystemFontEntry& b) {
		return Utils::CompareIgnoreCase(a.display_name, b.display_name);
	});
	for(auto& e : sys_fonts)
		out.push_back(std::move(e));
#else
	(void)out;
	(void)seen_names;
#endif
}
#elif EDOPRO_MACOS
void EnumerateMacOSFonts(std::vector<SystemFontEntry>& out, std::set<std::wstring>& seen_names) {
	CTFontCollectionRef collection = CTFontCollectionCreateFromAvailableFonts(nullptr);
	if(!collection)
		return;
	CFArrayRef descriptors = CTFontCollectionCreateMatchingFontDescriptors(collection);
	std::vector<SystemFontEntry> sys_fonts;
	if(descriptors) {
		const CFIndex count = CFArrayGetCount(descriptors);
		for(CFIndex i = 0; i < count; ++i) {
			auto desc = static_cast<CTFontDescriptorRef>(CFArrayGetValueAtIndex(descriptors, i));
			auto nameRef = static_cast<CFStringRef>(CTFontDescriptorCopyAttribute(desc, kCTFontFamilyNameAttribute));
			auto urlRef = static_cast<CFURLRef>(CTFontDescriptorCopyAttribute(desc, kCTFontURLAttribute));
			if(nameRef && urlRef) {
				char nameBuf[256]{};
				char pathBuf[1024]{};
				if(CFStringGetCString(nameRef, nameBuf, sizeof(nameBuf), kCFStringEncodingUTF8) &&
				   CFURLGetFileSystemRepresentation(urlRef, true, reinterpret_cast<UInt8*>(pathBuf), sizeof(pathBuf))) {
					std::wstring wname = Utils::ToUnicodeIfNeeded(nameBuf);
					if(seen_names.insert(wname).second) {
						sys_fonts.push_back(SystemFontEntry{
							std::move(wname),
							Utils::ToPathString(pathBuf),
							0,
							false
						});
					}
				}
			}
			if(nameRef) CFRelease(nameRef);
			if(urlRef) CFRelease(urlRef);
		}
		CFRelease(descriptors);
	}
	CFRelease(collection);
	std::sort(sys_fonts.begin(), sys_fonts.end(), [](const SystemFontEntry& a, const SystemFontEntry& b) {
		return Utils::CompareIgnoreCase(a.display_name, b.display_name);
	});
	for(auto& e : sys_fonts)
		out.push_back(std::move(e));
}
#endif

} // namespace

std::vector<SystemFontEntry> EnumerateSystemFonts(epro::path_stringview bundled_dir) {
	std::vector<SystemFontEntry> out;
	std::set<std::wstring> seen_names;
	AppendBundledFonts(bundled_dir, out, seen_names);
#if EDOPRO_WINDOWS
	EnumerateWindowsDirectWriteFonts(out, seen_names);
#elif EDOPRO_LINUX
	EnumerateLinuxFonts(out, seen_names);
#elif EDOPRO_MACOS
	EnumerateMacOSFonts(out, seen_names);
#endif
	return out;
}

} // namespace ygo
