#include "asset_bootstrap.h"
#include "config.h"
#include "curl.h"
#include "fmt.h"
#include "logging.h"
#include "utils.h"
#include <irrlicht.h>
#if IRRLICHT_VERSION_MAJOR==1 && IRRLICHT_VERSION_MINOR==9
#include "IrrlichtCommonIncludes1.9/CFileSystem.h"
#else
#include "IrrlichtCommonIncludes/CFileSystem.h"
#endif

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
			"data_path": ".",
			"is_language": true,
			"language": "ja",
			"not_git_repo": true,
			"should_update": false,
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
			"roomlist_type": "preset_only"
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
	"textfont = fonts/Inter-Regular.ttf 12\n"
	"numfont = fonts/JetBrainsMono-Medium.ttf\n"
	"fallbackFonts = \"fonts/BIZUDPGothic-Regular.ttf 12\" \"fonts/NotoSansJP-Regular.otf 12\"\n"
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

struct HeaderCapture {
	std::string etag;
};

size_t CaptureEtagHeaderCb(char* buffer, size_t size, size_t nitems, void* userdata) {
	const size_t total = size * nitems;
	auto* cap = static_cast<HeaderCapture*>(userdata);
	std::string_view line(buffer, total);
	if(line.size() > 5) {
		auto prefix = line.substr(0, 5);
		bool is_etag = (prefix[0] == 'e' || prefix[0] == 'E') &&
					   (prefix[1] == 't' || prefix[1] == 'T') &&
					   (prefix[2] == 'a' || prefix[2] == 'A') &&
					   (prefix[3] == 'g' || prefix[3] == 'G') &&
					   prefix[4] == ':';
		if(is_etag) {
			std::string val(line.substr(5));
			while(!val.empty() && (val.front() == ' ' || val.front() == '\t')) val.erase(val.begin());
			while(!val.empty() && (val.back() == '\r' || val.back() == '\n' || val.back() == ' ')) val.pop_back();
			if(!val.empty())
				cap->etag = std::move(val);
		}
	}
	return total;
}

bool DownloadUrlWithEtag(const std::string& url, const std::string& dest_path, const std::string& etag_path, const std::string& ca_path, bool& out_updated, std::string& err_out) {
	out_updated = false;
	std::error_code ec;
	auto parent = fs::path(dest_path).parent_path();
	if(!parent.empty())
		fs::create_directories(parent, ec);

	std::string saved_etag;
	if(fs::exists(dest_path, ec) && fs::file_size(dest_path, ec) > 0 && fs::exists(etag_path, ec)) {
		std::ifstream ef(etag_path, std::ios::binary);
		if(ef) {
			std::getline(ef, saved_etag);
			while(!saved_etag.empty() && (saved_etag.back() == '\r' || saved_etag.back() == '\n' || saved_etag.back() == ' '))
				saved_etag.pop_back();
		}
	}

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

	struct curl_slist* headers = nullptr;
	if(!saved_etag.empty()) {
		std::string hdr = "If-None-Match: " + saved_etag;
		headers = curl_slist_append(headers, hdr.c_str());
	}

	HeaderCapture cap;
	char errbuf[CURL_ERROR_SIZE]{};
	curl_easy_setopt(curl, CURLOPT_URL, url.c_str());
	curl_easy_setopt(curl, CURLOPT_WRITEFUNCTION, WriteFileCb);
	curl_easy_setopt(curl, CURLOPT_WRITEDATA, fp);
	curl_easy_setopt(curl, CURLOPT_HEADERFUNCTION, CaptureEtagHeaderCb);
	curl_easy_setopt(curl, CURLOPT_HEADERDATA, &cap);
	if(headers)
		curl_easy_setopt(curl, CURLOPT_HTTPHEADER, headers);
	curl_easy_setopt(curl, CURLOPT_FOLLOWLOCATION, 1L);
	curl_easy_setopt(curl, CURLOPT_ACCEPT_ENCODING, "");
	curl_easy_setopt(curl, CURLOPT_CONNECTTIMEOUT, 15L);
	curl_easy_setopt(curl, CURLOPT_TIMEOUT, 120L);
	curl_easy_setopt(curl, CURLOPT_USERAGENT, "EDOProMod-Bootstrap/41.0.2");
	curl_easy_setopt(curl, CURLOPT_ERRORBUFFER, errbuf);
	if(!ca_path.empty() && fs::exists(ca_path, ec))
		curl_easy_setopt(curl, CURLOPT_CAINFO, ca_path.c_str());

	CURLcode res = curl_easy_perform(curl);
	long http_code = 0;
	curl_easy_getinfo(curl, CURLINFO_RESPONSE_CODE, &http_code);
	if(headers)
		curl_slist_free_all(headers);
	curl_easy_cleanup(curl);
	std::fclose(fp);

	if(res != CURLE_OK) {
		fs::remove(tmp_path, ec);
		err_out = epro::format("HTTP error ({}): {}", curl_easy_strerror(res), errbuf);
		return false;
	}

	if(http_code == 304) {
		fs::remove(tmp_path, ec);
		return true;
	}

	if(http_code < 200 || http_code >= 300 || !fs::exists(tmp_path, ec) || fs::file_size(tmp_path, ec) == 0) {
		fs::remove(tmp_path, ec);
		err_out = epro::format("HTTP {} downloading {}", http_code, url);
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

	if(!cap.etag.empty()) {
		std::ofstream ef(etag_path, std::ios::binary | std::ios::trunc);
		if(ef) ef << cap.etag << "\n";
	}
	out_updated = true;
	return true;
}

struct AssetSpec {
	std::string rel_path;
	std::vector<std::string> urls;
	bool critical = true;
};

bool ExtractZipStripTopDir(const std::string& zip_path, const std::string& dest_dir) {
	auto* fsys = new irr::io::CFileSystem();
	irr::io::IFileArchive* archive = nullptr;
	auto zip_irr = Utils::ToPathString(zip_path);
	const bool opened = fsys->addFileArchive({ zip_irr.data(), static_cast<irr::u32>(zip_irr.size()) }, false, false, irr::io::EFAT_ZIP, "", &archive);
	if(!opened || !archive) {
		fsys->drop();
		return false;
	}
	archive->grab();
	auto* filelist = archive->getFileList();
	const irr::u32 count = filelist->getFileCount();
	std::vector<char> buf(65536);
	std::error_code ec;
	fs::create_directories(dest_dir, ec);

	size_t extracted = 0;
	for(irr::u32 i = 0; i < count; ++i) {
		if(filelist->isDirectory(i))
			continue;
		const auto raw_name = filelist->getFullFileName(i);
		std::string rel = Utils::ToUTF8IfNeeded({ raw_name.c_str(), raw_name.size() });
		for(char& c : rel) if(c == '\\') c = '/';
		// Strip top-level GitHub archive prefix (e.g. "CardScripts-master/")
		const size_t slash = rel.find('/');
		if(slash == std::string::npos || slash + 1 >= rel.size())
			continue;
		rel = rel.substr(slash + 1);
		if(rel.empty() || rel.find("..") != std::string::npos)
			continue;

		fs::path out_path = fs::path(dest_dir) / fs::path(rel);
		fs::create_directories(out_path.parent_path(), ec);
		irr::io::IReadFile* reader = archive->createAndOpenFile(i);
		if(!reader)
			continue;
		std::ofstream out(out_path, std::ios::binary | std::ios::trunc);
		if(out) {
			long to_read = reader->getSize();
			while(to_read > 0) {
				const auto chunk = static_cast<size_t>(std::min<long>(to_read, static_cast<long>(buf.size())));
				const auto got = reader->read(buf.data(), chunk);
				if(got <= 0)
					break;
				out.write(buf.data(), got);
				to_read -= got;
			}
			++extracted;
		}
		reader->drop();
	}

	archive->drop();
	fsys->drop();
	return extracted > 0;
}

bool EnsureCardScriptsSynced(const std::string& ca_path, bool force_check) {
	static std::mutex scripts_mtx;
	std::lock_guard<std::mutex> lk(scripts_mtx);

	std::error_code ec;
	const bool has_scripts = fs::exists("script/constant.lua", ec) && fs::file_size("script/constant.lua", ec) > 1024;
	if(has_scripts && !force_check)
		return true;

	const std::string zip_dest = "expansions/.cardscripts_master.zip";
	const std::string etag_path = "script/.cardscripts.etag";
	bool updated = false;
	std::string err;
	if(!has_scripts)
		epro::print("[EDOProMod] Downloading official ProjectIgnis/CardScripts archive...\n");
	const bool ok = DownloadUrlWithEtag(
		"https://codeload.github.com/ProjectIgnis/CardScripts/zip/refs/heads/master",
		zip_dest, etag_path, ca_path, updated, err);
	if(!ok) {
		ErrorLog("CardScripts sync failed: {}", err);
		return has_scripts;
	}
	if(updated || !has_scripts) {
		if(fs::exists(zip_dest, ec) && fs::file_size(zip_dest, ec) > 4096) {
			epro::print("[EDOProMod] Extracting official CardScripts into ./script/...\n");
			if(ExtractZipStripTopDir(zip_dest, "script")) {
				epro::print("[EDOProMod] Official CardScripts synced!\n");
			} else {
				ErrorLog("Failed extracting CardScripts zip archive.");
			}
			fs::remove(zip_dest, ec);
		}
	}
	return fs::exists("script/constant.lua", ec);
}

void SyncBaseDatabasesWithEtag(const std::string& ca_path) {
	static std::mutex cdb_mtx;
	std::lock_guard<std::mutex> lk(cdb_mtx);
	static constexpr const char* kBabelCdbs[] = {
		"cards.cdb", "cards-rush.cdb", "cards-skills.cdb", "cards-unofficial.cdb", "goat-entries.cdb"
	};
	const std::string kBabelBase = "https://raw.githubusercontent.com/ProjectIgnis/BabelCDB/master/";
	for(const char* name : kBabelCdbs) {
		bool updated = false;
		std::string err;
		const std::string dest = std::string("expansions/") + name;
		const std::string etag = std::string("expansions/.") + name + ".etag";
		if(DownloadUrlWithEtag(kBabelBase + name, dest, etag, ca_path, updated, err)) {
			if(updated)
				epro::print("[EDOProMod] Updated base database {}\n", dest);
		}
	}
}

} // namespace

bool BootstrapRuntimeAssetsIfNeeded(std::string& out_error) {
	std::error_code ec;
	for(const char* dir : {
			"config", "config/languages", "config/languages/ja",
			"expansions", "script", "sound", "sound/BGM",
			"sound/BGM/menu", "sound/BGM/deck", "sound/BGM/duel",
			"sound/BGM/advantage", "sound/BGM/disadvantage", "sound/BGM/win", "sound/BGM/lose",
			"fonts", "skin", "skin/Nordic", "skin/Nordic/textures",
			"textures", "deck", "replay", "pics", "pics/temp",
			"pics/field", "pics/cover", "pics/ocg", "pics/ocg/field", "puzzles", "repositories" }) {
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

	// Strings & ID mappings
	manifest.push_back({
		"config/strings.conf",
		{
			kIgnisBase + "config/strings.conf",
			"https://raw.githubusercontent.com/ProjectIgnis/DeltaBagooska/master/strings.conf"
		},
		true
	});
	manifest.push_back({
		"config/mappings.json",
		{
			"https://raw.githubusercontent.com/ProjectIgnis/DeltaBagooska/master/mappings.json"
		},
		false
	});

	// Official ProjectIgnis/BabelCDB base card databases (loaded from ./expansions/ on startup)
	const std::string kBabelBase = "https://raw.githubusercontent.com/ProjectIgnis/BabelCDB/master/";
	static constexpr const char* kBabelCdbs[] = {
		"cards.cdb", "cards-rush.cdb", "cards-skills.cdb", "cards-unofficial.cdb", "goat-entries.cdb"
	};
	for(const char* cdb : kBabelCdbs) {
		std::string rel = std::string("expansions/") + cdb;
		manifest.push_back({ rel, { kBabelBase + cdb }, false });
	}

	// Official EDOPro Sound Effects (sound/*.wav)
	static constexpr const char* kRequiredSounds[] = {
		"activate.wav", "addcounter.wav", "attack.wav", "chatmessage.wav", "coinflip.wav",
		"damage.wav", "destroyed.wav", "diceroll.wav", "draw.wav", "equip.wav",
		"flip.wav", "gainlp.wav", "nextturn.wav", "phase.wav", "playerenter.wav",
		"removecounter.wav", "set.wav", "shuffle.wav", "specialsummon.wav", "summon.wav"
	};
	for(const char* sfx : kRequiredSounds) {
		std::string rel = std::string("sound/") + sfx;
		manifest.push_back({ rel, { kIgnisBase + rel }, false });
	}

	// Official EDOPro BGM tracks (only download per scene folder if empty so custom user music is preserved)
	static constexpr std::pair<const char*, const char*> kDefaultBgms[] = {
		{ "sound/BGM/menu",         "Chad_Crouch_Barefoot.mp3" },
		{ "sound/BGM/deck",         "Chad_Crouch_Bon_Journe.mp3" },
		{ "sound/BGM/duel",         "Chad_Crouch_Algorithms.mp3" },
		{ "sound/BGM/advantage",    "Ketsa_Mission_Ready.mp3" },
		{ "sound/BGM/disadvantage", "Mid-Air_Machine_Underneath_the_World.mp3" },
		{ "sound/BGM/win",          "Steve_Combs_Small_Victory.mp3" },
		{ "sound/BGM/lose",         "littlerobotsoundfactory_jingle-lose.wav" }
	};
	for(const auto& [dir, filename] : kDefaultBgms) {
		bool has_track = false;
		for(auto& entry : fs::directory_iterator(dir, ec)) {
			if(!entry.is_regular_file(ec))
				continue;
			std::string ext = entry.path().extension().string();
			for(char& ch : ext)
				ch = static_cast<char>(std::tolower(static_cast<unsigned char>(ch)));
			if(ext == ".mp3" || ext == ".ogg" || ext == ".wav" || ext == ".flac") {
				has_track = true;
				break;
			}
		}
		if(!has_track) {
			std::string rel = std::string(dir) + "/" + filename;
			manifest.push_back({ rel, { kIgnisBase + rel }, false });
		}
	}

	// Starter decks if ./deck/ has no .ydk files yet
	bool has_any_deck = false;
	for(auto& entry : fs::directory_iterator("deck", ec)) {
		if(entry.is_regular_file(ec) && entry.path().extension() == ".ydk") {
			has_any_deck = true;
			break;
		}
	}
	if(!has_any_deck) {
		manifest.push_back({
			"deck/[Tactical-Try Deck] Decisive Strike Cyber Dragon.ydk",
			{ kIgnisBase + "deck/%5BTactical-Try%20Deck%5D%20Decisive%20Strike%20Cyber%20Dragon.ydk" },
			false
		});
		manifest.push_back({
			"deck/[Tactical-Try Deck] Eldlich the Conqueror.ydk",
			{ kIgnisBase + "deck/%5BTactical-Try%20Deck%5D%20Eldlich%20the%20Conqueror.ydk" },
			false
		});
		manifest.push_back({
			"deck/[Tactical-Try Deck] Exorcist Angels Exosister.ydk",
			{ kIgnisBase + "deck/%5BTactical-Try%20Deck%5D%20Exorcist%20Angels%20Exosister.ydk" },
			false
		});
	}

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
		"fonts/Inter-SemiBold.ttf",
		{
			kModBase + "fonts/Inter-SemiBold.ttf",
			"https://cdn.jsdelivr.net/fontsource/fonts/inter@latest/latin-600-normal.ttf"
		},
		false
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
		"gauge1.png", "gauge2.png", "windowbg.png", "textures/lim.png",
		"textures/lpf.png", "textures/bg.png", "textures/bg_menu.png", "textures/bg_deck.png"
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
	if(missing.empty()) {
		EnsureCardScriptsSynced(ca_path, false);
		return true;
	}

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
	EnsureCardScriptsSynced(ca_path, false);
	epro::print("[EDOProMod] Asset bootstrap complete!\n");
	return true;
}

bool EnsureJapaneseDatabaseFast(bool force_check) {
	static std::mutex ja_sync_mtx;
	std::lock_guard<std::mutex> lock(ja_sync_mtx);

	std::error_code ec;
	fs::create_directories("config/languages/ja", ec);
	const std::string ca_path = "./cacert.pem";
	ExportSystemCaBundle(ca_path);

	const std::string cdb_dest = "config/languages/ja/cards.cdb";
	const std::string str_dest = "config/languages/ja/strings.conf";

	// If an older git clone already placed ja-JP files in locales/ja-JP/, copy them into place first.
	const std::string legacy_cdb = "config/languages/ja/locales/ja-JP/cards.cdb";
	const std::string legacy_str = "config/languages/ja/locales/ja-JP/strings.conf";
	if(!fs::exists(cdb_dest, ec) && fs::exists(legacy_cdb, ec) && fs::file_size(legacy_cdb, ec) > 0)
		fs::copy_file(legacy_cdb, cdb_dest, fs::copy_options::overwrite_existing, ec);
	if(!fs::exists(str_dest, ec) && fs::exists(legacy_str, ec) && fs::file_size(legacy_str, ec) > 0)
		fs::copy_file(legacy_str, str_dest, fs::copy_options::overwrite_existing, ec);

	const bool has_local = fs::exists(cdb_dest, ec) && fs::file_size(cdb_dest, ec) > 1024 * 1024 &&
						   fs::exists(str_dest, ec) && fs::file_size(str_dest, ec) > 1024;
	if(has_local && !force_check)
		return true;

	bool str_updated = false;
	bool cdb_updated = false;
	std::string err1, err2;
	const bool ok1 = DownloadUrlWithEtag(
		"https://raw.githubusercontent.com/mycard/ygopro-database/master/locales/ja-JP/strings.conf",
		str_dest, "config/languages/ja/.strings.conf.etag", ca_path, str_updated, err1);
	const bool ok2 = DownloadUrlWithEtag(
		"https://raw.githubusercontent.com/mycard/ygopro-database/master/locales/ja-JP/cards.cdb",
		cdb_dest, "config/languages/ja/.cards.cdb.etag", ca_path, cdb_updated, err2);

	if(!ok1)
		ErrorLog("Fast JA strings.conf sync failed: {}", err1);
	if(!ok2)
		ErrorLog("Fast JA cards.cdb sync failed: {}", err2);
	if(str_updated || cdb_updated)
		epro::print("[EDOProMod] Japanese Card Database synced via fast HTTP (strings={}, cdb={})\n", str_updated, cdb_updated);

	return (ok1 && ok2) || has_local;
}

void StartBackgroundAssetUpdatesAsync() {
	static std::atomic<bool> started{ false };
	if(started.exchange(true))
		return;
	std::thread([]() {
		const std::string ca_path = "./cacert.pem";
		EnsureJapaneseDatabaseFast(true);
		SyncBaseDatabasesWithEtag(ca_path);
		EnsureCardScriptsSynced(ca_path, true);
	}).detach();
}

} // namespace ygo
