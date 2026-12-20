#ifndef ASSET_BOOTSTRAP_H
#define ASSET_BOOTSTRAP_H

#include <string>

namespace ygo {

// Ensures SSL CA bundle (./cacert.pem), default configs (configs.json, system.conf),
// strings.conf, bundled Google Fonts, Nordic skin assets, and base EDOPro textures
// exist in the current working directory—auto-downloading any missing files on first launch.
// Returns true if all critical startup files (cacert, strings.conf, at least 1 font, base textures)
// are available; otherwise sets `out_error`.
bool BootstrapRuntimeAssetsIfNeeded(std::string& out_error);

// Fast direct-HTTP ETag-cached sync of ONLY Japanese locales/ja-JP/cards.cdb (~12 MB)
// and locales/ja-JP/strings.conf (~49 KB) into ./config/languages/ja/.
// Avoids cloning the full multi-language git history of mycard/ygopro-database.
bool EnsureJapaneseDatabaseFast(bool force_check = false);

// Launches background ETag updates (Japanese DB + BabelCDB + CardScripts).
// Must be called AFTER DataHandler::LoadDatabases() completes to avoid file contention.
void StartBackgroundAssetUpdatesAsync();

} // namespace ygo

#endif // ASSET_BOOTSTRAP_H
