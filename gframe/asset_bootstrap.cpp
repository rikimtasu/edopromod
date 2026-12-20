#include "asset_bootstrap.h"
#include "config.h"
#include "curl.h"
#include "fmt.h"
#include "logging.h"
#include "utils.h"

#include <atomic>
#include <cstdint>
#include <filesystem>
#include <fstream>
#include <mutex>
#include <thread>
#include <vector>

#if defined(_WIN32)
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <wincrypt.h>
#endif

namespace fs = std::filesystem;

namespace ygo {

namespace {

constexpr const char* kDefaultConfigsJson = R"JSON({
	"repos": [
		{
			"url": "https://github.com/ProjectIgnis/DeltaBagooska",
			"repo_name": "Project Ignis updates",
			"repo_path": "./repositories/delta-bagooska",
			"has_core": true,
			"core_path": "bin",
			"data_path": "",
			"script_path": "script",
			"should_update": true,
			"should_read": true
		},
		{
			"url": "https://github.com/ProjectIgnis/LFLists",
			"repo_name": "Forbidden & Limited Card Lists",
			"repo_path": "./repositories/lflists",
			"lflist_path": ".",
			"should_update": true,
			"should_read": true
		},
		{
			"url": "https://github.com/ProjectIgnis/Puzzles",
			"repo_name": "Project Ignis puzzles",
			"repo_path": "./puzzles/Canon collection",
			"should_update": true,
			"should_read": true
		},
		{
			"url": "https://github.com/mycard/ygopro-database",
			"repo_name": "Japanese Card Database (ja)",
			"repo_path": "./config/languages/ja",
			"data_path": "locales/ja-JP",
			"is_language": true,
			"language": "ja",
			"should_update": true,
			"should_read": true
		}
	],
	"urls": [
		{
			"url": "default",
			"type": "pic"
		},
		{
			"url": "default",
			"type": "field"
		},
		{
			"url": "default",
			"type": "cover"
		}
	],
	"servers": [
		{
			"name": "MyCard / SrvPro OCG (Casual)",
			"address": "s1.ygo233.com",
			"duelport": 233,
			"roomaddress": "s1.ygo233.com",
			"roomlistprotocol": "http",
			"roomlistport": 23333,
			"protocol": "srvpro",
			"pinned_top": true,
			"roomlist_type": "http_srvpro"
		},
		{
			"name": "KoishiPro / SrvPro 23333",
			"address": "s1.ygo233.com",
			"duelport": 23333,
			"roomaddress": "s1.ygo233.com",
			"roomlistprotocol": "http",
			"roomlistport": 23333,
			"protocol": "srvpro",
			"pinned_top": true,
			"roomlist_type": "preset_only"
		},
		{
			"name": "EU Central (Casual)",
			"address": "eu.projectignis.org",
			"duelport": 7912,
			"roomaddress": "eu.projectignis.org",
			"roomlistprotocol": "http",
			"roomlistport": 7923,
			"protocol": "edopro",
			"pinned_top": false
		},
		{
			"name": "EU Central (Competitive)",
			"address": "eu.projectignis.org",
			"duelport": 7911,
			"roomaddress": "eu.projectignis.org",
			"roomlistprotocol": "http",
			"roomlistport": 7922,
			"protocol": "edopro",
			"pinned_top": false
		},
		{
			"name": "US West (Casual)",
			"address": "us.projectignis.org",
			"duelport": 7911,
			"roomaddress": "us.projectignis.org",
			"roomlistprotocol": "http",
			"roomlistport": 7922,
			"protocol": "edopro",
			"pinned_top": false
		},
		{
			"name": "US West (Competitive)",
			"address": "us.projectignis.org",
			"duelport": 7912,
			"roomaddress": "us.projectignis.org",
			"roomlistprotocol": "http",
			"roomlistport": 7923,
			"protocol": "edopro",
			"pinned_top": false
		},
		{
			"name": "Asia Central (Casual/Competitive)",
			"address": "ignis-duel.ygopro.cn",
			"duelport": 44444,
			"roomaddress": "ignis-room.ygopro.cn",
			"roomlistprotocol": "https",
			"roomlistport": 443,
			"protocol": "edopro",
			"pinned_top": false
		}
	]
}
)JSON";

constexpr const char* kDefaultSystemConf =
	"# EDOProMod default system.conf\n"
	"skin = Nordic\n"
	"auto_dpi_scale = 1\n"
	"dpi_scale = 1.000000\n"
	"antialias = 0\n"
	"vsync = 1\n"
	"maxFPS = 60\n"
	"textfont = fonts/Inter-Regular.ttf 13\n"
	"numfont = fonts/JetBrainsMono-Medium.ttf\n"
	"fallbackFonts = \"fonts/BIZUDPGothic-Regular.ttf 13\" \"fonts/NotoSansJP-Regular.otf 13\"\n"
	"language = English\n"
	"showFPS = 1\n";

static std::string Base64EncodeBytes(const uint8_t* data, size_t len) {
	static constexpr char kTab[] = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
	std::string out;
	out.reserve(((len + 2) / 3) * 4);
	for(size_t i = 0; i < len; i += 3) {
		uint32_t v = static_cast<uint32_t>(data[i]) << 16;
		if(i + 1 < len) v |= static_cast<uint32_t>(data[i + 1]) << 8;
		if(i + 2 < len) v |= static_cast<uint32_t>(data[i + 2]);
		out.push_back(kTab[(v >> 18) & 0x3fu]);
		out.push_back(kTab[(v >> 12) & 0x3fu]);
		out.push_back((i + 1 < len) ? kTab[(v >> 6) & 0x3fu] : '=');
		out.push_back((i + 2 < len) ? kTab[v & 0x3fu] : '=');
	}
	return out;
}

bool ExportSystemCaBundle(const std::string& dest_pem) {
	if(fs::exists(dest_pem) && fs::file_size(dest_pem) > 4096)
		return true;

#if defined(_WIN32)
	// Export Windows OS ROOT certificate store via crypt32.dll so OpenSSL libcurl + libgit2 work out of the box.
	HMODULE hCrypt = LoadLibraryW(L"crypt32.dll");
	if(hCrypt) {
		using OpenStoreFn = HCERTSTORE(WINAPI*)(HCRYPTPROV_LEGACY, LPCWSTR);
		using EnumCertsFn = PCCERT_CONTEXT(WINAPI*)(HCERTSTORE, PCCERT_CONTEXT);
		using CloseStoreFn = BOOL(WINAPI*)(HCERTSTORE, DWORD);
		auto pOpen = reinterpret_cast<OpenStoreFn>(reinterpret_cast<void*>(GetProcAddress(hCrypt, "CertOpenSystemStoreW")));
		auto pEnum = reinterpret_cast<EnumCertsFn>(reinterpret_cast<void*>(GetProcAddress(hCrypt, "CertEnumCertificatesInStore")));
		auto pClose = reinterpret_cast<CloseStoreFn>(reinterpret_cast<void*>(GetProcAddress(hCrypt, "CertCloseStore")));

		if(pOpen && pEnum && pClose) {
			HCERTSTORE store = pOpen(0, L"ROOT");
			if(store) {
				std::string pem_bundle;
				pem_bundle.reserve(256 * 1024);
				int cert_count = 0;
				PCCERT_CONTEXT ctx = nullptr;
				while((ctx = pEnum(store, ctx)) != nullptr) {
					if(!ctx->pbCertEncoded || ctx->cbCertEncoded == 0)
						continue;
					std::string b64 = Base64EncodeBytes(ctx->pbCertEncoded, ctx->cbCertEncoded);
					pem_bundle.append("-----BEGIN CERTIFICATE-----\n");
					for(size_t i = 0; i < b64.size(); i += 64) {
						pem_bundle.append(b64, i, std::min<size_t>(64, b64.size() - i));
						pem_bundle.push_back('\n');
					}
					pem_bundle.append("-----END CERTIFICATE-----\n");
					++cert_count;
				}
				pClose(store, 0);
				if(cert_count > 10) {
					std::ofstream out(dest_pem, std::ios::binary | std::ios::trunc);
					if(out) {
						out.write(pem_bundle.data(), static_cast<std::streamsize>(pem_bundle.size()));
						out.close();
						FreeLibrary(hCrypt);
						return true;
					}
				}
			}
		}
		FreeLibrary(hCrypt);
	}
#else
	static constexpr const char* kSystemBundles[] = {
		"/etc/ssl/certs/ca-certificates.crt",
		"/etc/pki/tls/certs/ca-bundle.crt",
		"/etc/ssl/ca-bundle.pem",
		"/etc/ssl/cert.pem"
	};
	for(const char* src : kSystemBundles) {
		std::error_code ec;
		if(fs::exists(src, ec) && fs::file_size(src, ec) > 4096) {
			if(fs::copy_file(src, dest_pem, fs::copy_options::overwrite_existing, ec))
				return true;
		}
	}
#endif
	return false;
}

size_t WriteFileCb(char* ptr, size_t size, size_t nmemb, void* userdata) {
	auto* f = static_cast<FILE*>(userdata);
	return std::fwrite(ptr, size, nmemb, f);
}

bool DownloadUrlToFile(const std::string& url, const std::string& dest_path, const std::string& ca_path, std::string& err_out) {
	std::error_code ec;
	auto parent = fs::path(dest_path).parent_path();
	if(!parent.empty())
		fs::create_directories(parent, ec);

	const std::string tmp_path = dest_path + ".part";
	FILE* fp = std::fopen(tmp_path.c_str(), "wb");
	if(!fp) {
		err_out = "Cannot open for write: " + tmp_path;
		return false;
	}

	CURL* curl = curl_easy_init();
	if(!curl) {
		std::fclose(fp);
		fs::remove(tmp_path, ec);
		err_out = "curl_easy_init failed";
		return false;
	}

	char errbuf[CURL_ERROR_SIZE]{};
	curl_easy_setopt(curl, CURLOPT_URL, url.c_str());
	curl_easy_setopt(curl, CURLOPT_WRITEFUNCTION, WriteFileCb);
	curl_easy_setopt(curl, CURLOPT_WRITEDATA, fp);
	curl_easy_setopt(curl, CURLOPT_FOLLOWLOCATION, 1L);
	curl_easy_setopt(curl, CURLOPT_FAILONERROR, 1L);
	curl_easy_setopt(curl, CURLOPT_CONNECTTIMEOUT, 15L);
	curl_easy_setopt(curl, CURLOPT_TIMEOUT, 60L);
	curl_easy_setopt(curl, CURLOPT_USERAGENT, "EDOProMod-Bootstrap/41.0.2");
	curl_easy_setopt(curl, CURLOPT_ERRORBUFFER, errbuf);
	if(!ca_path.empty() && fs::exists(ca_path, ec))
		curl_easy_setopt(curl, CURLOPT_CAINFO, ca_path.c_str());

	CURLcode res = curl_easy_perform(curl);
	curl_easy_cleanup(curl);
	std::fclose(fp);

	if(res != CURLE_OK) {
		fs::remove(tmp_path, ec);
		err_out = epro::format("HTTP error ({}): {}", curl_easy_strerror(res), errbuf);
		return false;
	}

	if(!fs::exists(tmp_path, ec) || fs::file_size(tmp_path, ec) == 0) {
		fs::remove(tmp_path, ec);
		err_out = "Downloaded empty file from " + url;
		return false;
	}

	fs::rename(tmp_path, dest_path, ec);
	if(ec) {
		fs::copy_file(tmp_path, dest_path, fs::copy_options::overwrite_existing, ec);
		fs::remove(tmp_path, ec);
		if(ec) {
			err_out = "Failed moving downloaded file to " + dest_path;
			return false;
		}
	}
	return true;
}

struct AssetSpec {
	std::string rel_path;
	std::vector<std::string> urls;
	bool critical = true;
};

} // namespace

bool BootstrapRuntimeAssetsIfNeeded(std::string& out_error) {
	std::error_code ec;
	for(const char* dir : {
			"config", "config/languages", "config/languages/ja",
			"fonts", "skin", "skin/Nordic", "skin/Nordic/textures",
			"textures", "deck", "replay", "pics", "pics/temp",
			"pics/field", "pics/cover", "puzzles", "repositories" }) {
		fs::create_directories(dir, ec);
	}

	// 1. Ensure SSL CA bundle exists so both libcurl and OpenSSL libgit2 trust GitHub HTTPS.
	const std::string ca_path = "./cacert.pem";
	ExportSystemCaBundle(ca_path);

	// 2. Ensure default configs.json & system.conf exist.
	if(!fs::exists("./config/configs.json", ec) || fs::file_size("./config/configs.json", ec) == 0) {
		std::ofstream f("./config/configs.json", std::ios::binary | std::ios::trunc);
		if(f) f << kDefaultConfigsJson;
	}
	if(!fs::exists("./config/system.conf", ec) || fs::file_size("./config/system.conf", ec) == 0) {
		std::ofstream f("./config/system.conf", std::ios::binary | std::ios::trunc);
		if(f) f << kDefaultSystemConf;
	}

	// 3. Build manifest of all required runtime files and check which are missing.
	const std::string kIgnisBase = "https://raw.githubusercontent.com/ProjectIgnis/Distribution/master/";
	const std::string kModBase = "https://raw.githubusercontent.com/rikimtasu/edopromod/mod-main/";

	std::vector<AssetSpec> manifest;

	// Strings
	manifest.push_back({
		"config/strings.conf",
		{
			kIgnisBase + "config/strings.conf",
			"https://raw.githubusercontent.com/ProjectIgnis/DeltaBagooska/master/strings.conf"
		},
		true
	});

	// Bundled OFL Google Fonts
	manifest.push_back({
		"fonts/Inter-Regular.ttf",
		{
			kModBase + "fonts/Inter-Regular.ttf",
			"https://github.com/google/fonts/raw/main/ofl/inter/Inter%5Bopsz%2Cwght%5D.ttf"
		},
		true
	});
	manifest.push_back({
		"fonts/BIZUDPGothic-Regular.ttf",
		{
			kModBase + "fonts/BIZUDPGothic-Regular.ttf",
			"https://github.com/google/fonts/raw/main/ofl/bizudpgothic/BIZUDPGothic-Regular.ttf"
		},
		false
	});
	manifest.push_back({
		"fonts/JetBrainsMono-Medium.ttf",
		{
			kModBase + "fonts/JetBrainsMono-Medium.ttf",
			"https://github.com/google/fonts/raw/main/ofl/jetbrainsmono/JetBrainsMono%5Bwght%5D.ttf"
		},
		true
	});
	manifest.push_back({
		"fonts/NotoSansJP-Regular.otf",
		{
			kIgnisBase + "fonts/NotoSansJP-Regular.otf",
			"https://github.com/notofonts/noto-cjk/raw/main/Sans/OTF/Japanese/NotoSansCJKjp-Regular.otf"
		},
		false
	});

	// Nordic Skin assets
	static constexpr const char* kNordicFiles[] = {
		"skin.xml", "button.png", "ButtonFocused.png", "ButtonPressed.png", "ButtonDisabled.png",
		"sunkenpane.png", "SunkenPaneFocused.png", "TabControl.png", "TabButton.png", "TabButtonPressed.png",
		"MenuBar.png", "MenuPane.png", "MenuPressed.png", "CheckBox.png", "CheckBoxDisabled.png",
		"gauge1.png", "gauge2.png", "windowbg.png", "textures/lim.png"
	};
	for(const char* f : kNordicFiles) {
		std::string rel = std::string("skin/Nordic/") + f;
		manifest.push_back({ rel, { kModBase + rel }, false });
	}

	// Required base textures loaded by ImageManager::Initial()
	static constexpr const char* kRequiredTextures[] = {
		"act.png", "attack.png", "bg.png", "bg_deck.png", "bg_menu.png",
		"chain.png", "chaintarget.png", "checkbox_16.png", "checkbox_32.png", "checkbox_64.png",
		"cover.png", "cover2.png", "equip.png", "f1.jpg", "f2.jpg", "f3.jpg",
		"field.png", "field2.png", "field3.png", "field4.png",
		"field-transparent.png", "field-transparent2.png", "field-transparent3.png", "field-transparent4.png",
		"fieldSP.png", "fieldSP2.png", "fieldSP3.png", "fieldSP4.png",
		"field-transparentSP.png", "field-transparentSP2.png", "field-transparentSP3.png", "field-transparentSP4.png",
		"lim.png", "lp.png", "lpf.png", "lpf3.png", "mask.png",
		"negated.png", "number.png", "ot.png", "settings.png", "target.png", "unknown.jpg"
	};
	for(const char* tex : kRequiredTextures) {
		std::string rel = std::string("textures/") + tex;
		bool crit = (std::string_view(tex) != "bg_deck.png" && std::string_view(tex) != "bg_menu.png" &&
					 std::string_view(tex) != "checkbox_16.png" && std::string_view(tex) != "checkbox_32.png" &&
					 std::string_view(tex) != "checkbox_64.png" && std::string_view(tex) != "lpf3.png");
		manifest.push_back({ rel, { kIgnisBase + rel }, crit });
	}

	std::vector<AssetSpec> missing;
	for(const auto& item : manifest) {
		if(!fs::exists(item.rel_path, ec) || fs::file_size(item.rel_path, ec) == 0)
			missing.push_back(item);
	}
	if(missing.empty())
		return true;

	epro::print("[EDOProMod] Auto-downloading {} missing runtime assets...\n", missing.size());

	std::atomic<size_t> next_idx{ 0 };
	std::atomic<size_t> done_count{ 0 };
	std::mutex err_mtx;
	std::string first_critical_err;

	const size_t num_workers = std::min<size_t>(6, missing.size());
	std::vector<std::thread> workers;
	workers.reserve(num_workers);
	for(size_t w = 0; w < num_workers; ++w) {
		workers.emplace_back([&]() {
			while(true) {
				const size_t idx = next_idx.fetch_add(1);
				if(idx >= missing.size())
					break;
				const auto& item = missing[idx];
				bool ok = false;
				std::string last_err;
				for(const auto& url : item.urls) {
					if(DownloadUrlToFile(url, item.rel_path, ca_path, last_err)) {
						ok = true;
						break;
					}
				}
				const size_t done = done_count.fetch_add(1) + 1;
				if(ok) {
					epro::print("[EDOProMod] ({}/{}) Downloaded {}\n", done, missing.size(), item.rel_path);
				} else {
					ErrorLog("Asset bootstrap failed for {}: {}", item.rel_path, last_err);
					if(item.critical) {
						std::lock_guard<std::mutex> lk(err_mtx);
						if(first_critical_err.empty())
							first_critical_err = epro::format("Failed to auto-download {}: {}", item.rel_path, last_err);
					}
				}
			}
		});
	}
	for(auto& t : workers)
		t.join();

	if(!first_critical_err.empty()) {
		out_error = first_critical_err;
		return false;
	}
	epro::print("[EDOProMod] Asset bootstrap complete!\n");
	return true;
}

} // namespace ygo
