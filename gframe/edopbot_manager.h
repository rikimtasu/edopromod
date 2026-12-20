#ifndef EDOPBOT_MANAGER_H
#define EDOPBOT_MANAGER_H

#include <atomic>
#include <cstdint>
#include <mutex>
#include <string>
#include <thread>
#include <vector>
#include "text_types.h"

namespace ygo {

struct EdopbotLaunchOptions {
	std::wstring deck_name;         // Local deck name under deck/ (without .ydk)
	std::wstring autobuild_query;   // Optional -autobuild "<DeckType>"
	std::string format = "ocg";     // tcg | ocg | md | none
	bool go_first = true;           // -go-first
	int think_ms = 400;             // 100 | 400 | 1200
	uint16_t port = 0;              // Loopback port on 127.0.0.1
	std::string password;           // Random room password
};

struct EdopbotAssetPaths {
	epro::path_string bot_exe;
	epro::path_string indexer_exe;
	epro::path_string deckopt_exe;
	epro::path_string cdb_path;
	epro::path_string ja_cdb_path;
	epro::path_string scripts_dir;
	epro::path_string lflists_dir;
	epro::path_string index_db;
};

enum class DeckOptAction {
	ANALYZE,
	OPTIMIZE,
	AUTOBUILD,
	AUTOBUILD_FROM_DECK,
	BREW
};

struct DeckOptRequest {
	DeckOptAction action = DeckOptAction::ANALYZE;
	std::wstring query;
	std::string format = "ocg";
	int target_size = 40;
	int side_size = 15;
	int sim_hands = 32;
	bool optimize = true;
	epro::path_string input_ydk;
	epro::path_string output_ydk;
};

struct DeckOptResult {
	bool success = false;
	bool load_output_deck = false;
	epro::path_string output_ydk;
	std::wstring suggested_deck_name;
	std::string report_text;
};

class EdopbotManager {
public:
	EdopbotManager();
	~EdopbotManager();

	EdopbotManager(const EdopbotManager&) = delete;
	EdopbotManager& operator=(const EdopbotManager&) = delete;

	static std::string GenerateRandomPassword(size_t length = 12);
	static EdopbotAssetPaths ResolveLiveAssetPaths();

	bool LaunchBot(const EdopbotLaunchOptions& opts, std::string& out_error);
	void StopBot();
	bool IsBotRunning() const;

	// Runs indexer in the background if cards.cdb or CardScripts is newer than card_index.db.
	void TriggerBackgroundIndexIfNeeded();

	std::string GetLastLogLine() const;
	std::vector<std::string> GetRecentLogs() const;

	// Deck Editor integration (edopbot deckopt sidecar)
	std::vector<std::wstring> GetDeckTypePresets(const std::string& format = "ocg");
	bool StartDeckOptJob(const DeckOptRequest& req, std::string& out_error);
	bool IsDeckOptRunning() const;
	bool PollDeckOptResult(DeckOptResult& out_res);
	std::string GetDeckOptStatus() const;

	bool LaunchDeckOptWebUI(std::string& out_url, std::string& out_error);
	void StopDeckOptWebUI();

private:
	void AppendLog(std::string line);

	mutable std::mutex mtx_;
	std::vector<std::string> recent_logs_;
	std::atomic<bool> running_{ false };
	std::atomic<bool> indexing_{ false };

	mutable std::mutex deckopt_mtx_;
	std::atomic<bool> deckopt_running_{ false };
	bool deckopt_has_result_ = false;
	DeckOptResult deckopt_result_;
	std::string deckopt_status_;
	std::thread deckopt_thread_;

#if defined(_WIN32)
	void* job_handle_ = nullptr;
	void* proc_handle_ = nullptr;
	void* pipe_read_ = nullptr;
	void* webui_job_handle_ = nullptr;
	void* webui_proc_handle_ = nullptr;
#else
	int child_pgid_ = -1;
	int pipe_read_fd_ = -1;
	int webui_pgid_ = -1;
#endif
	std::thread reader_thread_;
	std::thread indexer_thread_;
};

extern EdopbotManager gEdopbotManager;

} // namespace ygo

#endif // EDOPBOT_MANAGER_H
