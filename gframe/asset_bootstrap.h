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

} // namespace ygo

#endif // ASSET_BOOTSTRAP_H
