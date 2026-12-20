#include "edopbot_manager.h"
#include "bufferio.h"
#include "deck_manager.h"
#include "fmt.h"
#include "logging.h"
#include "utils.h"

#include <filesystem>
#include <random>
#include <sstream>

#if defined(_WIN32)
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#else
#include <csignal>
#include <fcntl.h>
#include <sys/types.h>
#include <sys/wait.h>
#include <unistd.h>
#endif

namespace fs = std::filesystem;

namespace ygo {

EdopbotManager gEdopbotManager;

EdopbotManager::EdopbotManager() = default;

EdopbotManager::~EdopbotManager() {
	StopBot();
	StopDeckOptWebUI();
	if(deckopt_thread_.joinable())
		deckopt_thread_.join();
	if(indexer_thread_.joinable())
		indexer_thread_.join();
}

std::string EdopbotManager::GenerateRandomPassword(size_t length) {
	static constexpr char kAlphabet[] = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789";
	std::random_device rd;
	std::mt19937_64 gen(rd());
	std::uniform_int_distribution<size_t> dist(0, sizeof(kAlphabet) - 2);
	std::string out;
	out.reserve(length);
	for(size_t i = 0; i < length; ++i)
		out.push_back(kAlphabet[dist(gen)]);
	return out;
}

static epro::path_string FindFirstExisting(std::initializer_list<epro::path_stringview> candidates) {
	for(auto c : candidates) {
		if(Utils::FileExists(c))
			return epro::path_string{ c };
	}
	return {};
}

static epro::path_string FindFirstExistingDir(std::initializer_list<epro::path_stringview> candidates) {
	for(auto c : candidates) {
		if(Utils::DirectoryExists(c))
			return epro::path_string{ c };
	}
	return {};
}

EdopbotAssetPaths EdopbotManager::ResolveLiveAssetPaths() {
	EdopbotAssetPaths p;
#if defined(_WIN32)
	p.bot_exe = FindFirstExisting({
		EPRO_TEXT("./sidecars/edopbot/edopbot.exe"),
		EPRO_TEXT("./runtime/sidecars/edopbot/edopbot.exe"),
		EPRO_TEXT("../runtime/sidecars/edopbot/edopbot.exe"),
		EPRO_TEXT("../../runtime/sidecars/edopbot/edopbot.exe"),
		EPRO_TEXT("./edopbot/edopbot.exe"),
		EPRO_TEXT("./edopbot.exe")
	});
	p.indexer_exe = FindFirstExisting({
		EPRO_TEXT("./sidecars/edopbot/indexer.exe"),
		EPRO_TEXT("./runtime/sidecars/edopbot/indexer.exe"),
		EPRO_TEXT("../runtime/sidecars/edopbot/indexer.exe"),
		EPRO_TEXT("../../runtime/sidecars/edopbot/indexer.exe"),
		EPRO_TEXT("./edopbot/indexer.exe"),
		EPRO_TEXT("./indexer.exe")
	});
	p.deckopt_exe = FindFirstExisting({
		EPRO_TEXT("./sidecars/edopbot/deckopt.exe"),
		EPRO_TEXT("./runtime/sidecars/edopbot/deckopt.exe"),
		EPRO_TEXT("../runtime/sidecars/edopbot/deckopt.exe"),
		EPRO_TEXT("../../runtime/sidecars/edopbot/deckopt.exe"),
		EPRO_TEXT("./edopbot/deckopt.exe"),
		EPRO_TEXT("./deckopt.exe")
	});
#else
	p.bot_exe = FindFirstExisting({
		EPRO_TEXT("./sidecars/edopbot/edopbot"),
		EPRO_TEXT("./runtime/sidecars/edopbot/edopbot"),
		EPRO_TEXT("../runtime/sidecars/edopbot/edopbot"),
		EPRO_TEXT("../../runtime/sidecars/edopbot/edopbot"),
		EPRO_TEXT("./edopbot/edopbot"),
		EPRO_TEXT("./edopbot")
	});
	p.indexer_exe = FindFirstExisting({
		EPRO_TEXT("./sidecars/edopbot/indexer"),
		EPRO_TEXT("./runtime/sidecars/edopbot/indexer"),
		EPRO_TEXT("../runtime/sidecars/edopbot/indexer"),
		EPRO_TEXT("../../runtime/sidecars/edopbot/indexer"),
		EPRO_TEXT("./edopbot/indexer"),
		EPRO_TEXT("./indexer")
	});
	p.deckopt_exe = FindFirstExisting({
		EPRO_TEXT("./sidecars/edopbot/deckopt"),
		EPRO_TEXT("./runtime/sidecars/edopbot/deckopt"),
		EPRO_TEXT("../runtime/sidecars/edopbot/deckopt"),
		EPRO_TEXT("../../runtime/sidecars/edopbot/deckopt"),
		EPRO_TEXT("./edopbot/deckopt"),
		EPRO_TEXT("./deckopt")
	});
#endif

	// Point directly at EDOPro's live card DBs and scripts without duplicating data
	p.cdb_path = FindFirstExisting({
		EPRO_TEXT("./expansions/cards.cdb"),
		EPRO_TEXT("./cards.cdb"),
		EPRO_TEXT("./repositories/delta-bagooska/cards.cdb"),
		EPRO_TEXT("./repositories/cards/cards.cdb")
	});
	if(p.cdb_path.empty() && Utils::DirectoryExists(EPRO_TEXT("./repositories"))) {
		std::error_code ec;
		for(auto& entry : fs::recursive_directory_iterator("./repositories", ec)) {
			if(entry.is_regular_file(ec) && entry.path().filename() == "cards.cdb") {
				p.cdb_path = Utils::ToPathString(entry.path().string());
				break;
			}
		}
	}

	p.ja_cdb_path = FindFirstExisting({
		EPRO_TEXT("./config/languages/ja/cards.cdb"),
		EPRO_TEXT("./config/languages/ja/locales/ja-JP/cards.cdb")
	});

	p.scripts_dir = FindFirstExistingDir({
		EPRO_TEXT("./script"),
		EPRO_TEXT("./repositories/delta-bagooska/script"),
		EPRO_TEXT("./repositories/scripts"),
		EPRO_TEXT("./repositories/CardScripts")
	});
	if(p.scripts_dir.empty() && Utils::DirectoryExists(EPRO_TEXT("./repositories"))) {
		std::error_code ec;
		for(auto& entry : fs::directory_iterator("./repositories", ec)) {
			if(entry.is_directory(ec)) {
				auto sub = entry.path() / "script";
				if(fs::is_directory(sub, ec)) {
					p.scripts_dir = Utils::ToPathString(sub.string());
					break;
				}
			}
		}
	}

	p.lflists_dir = FindFirstExistingDir({
		EPRO_TEXT("./repositories/lflists"),
		EPRO_TEXT("./lflists")
	});

	p.index_db = EPRO_TEXT("./config/card_index.db");
	return p;
}

void EdopbotManager::AppendLog(std::string line) {
	if(line.empty())
		return;
	std::lock_guard<std::mutex> lk(mtx_);
	if(recent_logs_.size() >= 64)
		recent_logs_.erase(recent_logs_.begin());
	recent_logs_.push_back(std::move(line));
}

std::string EdopbotManager::GetLastLogLine() const {
	std::lock_guard<std::mutex> lk(mtx_);
	return recent_logs_.empty() ? std::string{} : recent_logs_.back();
}

std::vector<std::string> EdopbotManager::GetRecentLogs() const {
	std::lock_guard<std::mutex> lk(mtx_);
	return recent_logs_;
}

bool EdopbotManager::IsBotRunning() const {
	return running_.load();
}

#if defined(_WIN32)
static std::wstring QuoteWinArg(const std::wstring& arg) {
	if(arg.empty()) return L"\"\"";
	if(arg.find_first_of(L" \t\"") == std::wstring::npos) return arg;
	std::wstring out = L"\"";
	for(wchar_t ch : arg) {
		if(ch == L'"') out.append(L"\\\"");
		else out.push_back(ch);
	}
	out.push_back(L'"');
	return out;
}
#endif

bool EdopbotManager::LaunchBot(const EdopbotLaunchOptions& opts, std::string& out_error) {
	StopBot();
	const auto paths = ResolveLiveAssetPaths();
	if(paths.bot_exe.empty()) {
		out_error = "edopbot binary not found under ./sidecars/edopbot/";
		AppendLog(out_error);
		return false;
	}

	std::vector<std::wstring> args;
	args.push_back(Utils::ToUnicodeIfNeeded(paths.bot_exe));
	args.push_back(L"-host");
	args.push_back(L"127.0.0.1");
	args.push_back(L"-port");
	args.push_back(std::to_wstring(opts.port));
	args.push_back(L"-mode");
	args.push_back(L"join");
	args.push_back(L"-protocol");
	args.push_back(L"edopro");
	args.push_back(L"-name");
	args.push_back(L"EDOPBot");
	args.push_back(L"-wait=true");
	args.push_back(L"-rematch=true");
	if(!opts.password.empty()) {
		args.push_back(L"-pass");
		args.push_back(BufferIO::DecodeUTF8(opts.password));
	}
	args.push_back(opts.go_first ? L"-go-first=true" : L"-go-first=false");
	args.push_back(L"-think");
	args.push_back(std::to_wstring(std::max(50, opts.think_ms)) + L"ms");

	if(!opts.autobuild_query.empty()) {
		args.push_back(L"-autobuild");
		args.push_back(opts.autobuild_query);
		if(!opts.format.empty()) {
			args.push_back(L"-format");
			args.push_back(BufferIO::DecodeUTF8(opts.format));
		}
	} else if(!opts.deck_name.empty()) {
		auto deck_path = DeckManager::GetDeckPath(Utils::ToPathString(opts.deck_name));
		args.push_back(L"-deck");
		args.push_back(Utils::ToUnicodeIfNeeded(deck_path));
		if(!opts.format.empty()) {
			args.push_back(L"-format");
			args.push_back(BufferIO::DecodeUTF8(opts.format));
		}
	} else {
		// Fallback when ./deck/ has no selectable .ydk file
		args.push_back(L"-autobuild");
		args.push_back(L"Blue-Eyes");
		args.push_back(L"-format");
		args.push_back(BufferIO::DecodeUTF8(opts.format.empty() ? "ocg" : opts.format));
	}

	// Ensure card_index.db exists before launching edopbot (needed for search + autobuild)
	{
		std::error_code ec;
		if((!fs::exists(Utils::ToUTF8IfNeeded(paths.index_db), ec) || fs::file_size(Utils::ToUTF8IfNeeded(paths.index_db), ec) < 4096) &&
		   !paths.indexer_exe.empty() && !paths.cdb_path.empty() && !paths.scripts_dir.empty()) {
#if defined(_WIN32)
			std::wstring idx_cmd = QuoteWinArg(Utils::ToUnicodeIfNeeded(paths.indexer_exe)) +
				L" -cdb " + QuoteWinArg(Utils::ToUnicodeIfNeeded(paths.cdb_path)) +
				L" -scripts " + QuoteWinArg(Utils::ToUnicodeIfNeeded(paths.scripts_dir)) +
				L" -out " + QuoteWinArg(Utils::ToUnicodeIfNeeded(paths.index_db));
			STARTUPINFOW idx_si{};
			idx_si.cb = sizeof(idx_si);
			PROCESS_INFORMATION idx_pi{};
			if(CreateProcessW(nullptr, idx_cmd.data(), nullptr, nullptr, FALSE, CREATE_NO_WINDOW, nullptr, nullptr, &idx_si, &idx_pi)) {
				WaitForSingleObject(idx_pi.hProcess, 60000);
				CloseHandle(idx_pi.hThread);
				CloseHandle(idx_pi.hProcess);
			}
#endif
		}
	}
	// Give the human loopback client a moment to send CTOS_CREATE_GAME before edopbot dials.
	std::this_thread::sleep_for(std::chrono::milliseconds(150));

	if(!paths.cdb_path.empty()) {
		args.push_back(L"-cdb");
		args.push_back(Utils::ToUnicodeIfNeeded(paths.cdb_path));
	}
	if(!paths.scripts_dir.empty()) {
		args.push_back(L"-scripts");
		args.push_back(Utils::ToUnicodeIfNeeded(paths.scripts_dir));
	}
	if(!paths.lflists_dir.empty()) {
		args.push_back(L"-lflists");
		args.push_back(Utils::ToUnicodeIfNeeded(paths.lflists_dir));
	}
	if(!paths.index_db.empty()) {
		args.push_back(L"-index");
		args.push_back(Utils::ToUnicodeIfNeeded(paths.index_db));
	}

#if defined(_WIN32)
	HANDLE job = CreateJobObjectW(nullptr, nullptr);
	if(job) {
		JOBOBJECT_EXTENDED_LIMIT_INFORMATION jeli{};
		jeli.BasicLimitInformation.LimitFlags = JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE;
		SetInformationJobObject(job, JobObjectExtendedLimitInformation, &jeli, sizeof(jeli));
	}

	SECURITY_ATTRIBUTES sa{};
	sa.nLength = sizeof(sa);
	sa.bInheritHandle = TRUE;
	HANDLE hRead = nullptr, hWrite = nullptr;
	if(!CreatePipe(&hRead, &hWrite, &sa, 0)) {
		if(job) CloseHandle(job);
		out_error = "Failed to create sidecar output pipe";
		return false;
	}
	SetHandleInformation(hRead, HANDLE_FLAG_INHERIT, 0);

	std::wstring cmdline;
	for(size_t i = 0; i < args.size(); ++i) {
		if(i > 0) cmdline.push_back(L' ');
		cmdline.append(QuoteWinArg(args[i]));
	}

	STARTUPINFOW si{};
	si.cb = sizeof(si);
	si.dwFlags = STARTF_USESTDHANDLES;
	si.hStdOutput = hWrite;
	si.hStdError = hWrite;
	si.hStdInput = nullptr;

	PROCESS_INFORMATION pi{};
	BOOL ok = CreateProcessW(
		nullptr,
		cmdline.data(),
		nullptr,
		nullptr,
		TRUE,
		CREATE_NO_WINDOW | CREATE_SUSPENDED,
		nullptr,
		nullptr,
		&si,
		&pi
	);
	CloseHandle(hWrite);

	if(!ok) {
		CloseHandle(hRead);
		if(job) CloseHandle(job);
		out_error = epro::format("Failed to spawn edopbot (Win32 error {})", GetLastError());
		AppendLog(out_error);
		return false;
	}

	if(job)
		AssignProcessToJobObject(job, pi.hProcess);
	ResumeThread(pi.hThread);
	CloseHandle(pi.hThread);

	job_handle_ = job;
	proc_handle_ = pi.hProcess;
	pipe_read_ = hRead;
	running_.store(true);

	reader_thread_ = std::thread([this, hRead]() {
		char buf[1024];
		std::string pending;
		DWORD bytesRead = 0;
		while(ReadFile(hRead, buf, sizeof(buf), &bytesRead, nullptr) && bytesRead > 0) {
			pending.append(buf, bytesRead);
			size_t nl = 0;
			while((nl = pending.find('\n')) != std::string::npos) {
				std::string line = pending.substr(0, nl);
				if(!line.empty() && line.back() == '\r') line.pop_back();
				pending.erase(0, nl + 1);
				AppendLog(line);
			}
		}
		if(!pending.empty())
			AppendLog(pending);
		running_.store(false);
	});
	return true;
#else
	int pipefd[2];
	if(pipe(pipefd) != 0) {
		out_error = "Failed to create sidecar output pipe";
		return false;
	}
	std::vector<std::string> utf8_args;
	std::vector<char*> argv;
	utf8_args.reserve(args.size());
	for(const auto& a : args)
		utf8_args.push_back(BufferIO::EncodeUTF8(a));
	for(auto& a : utf8_args)
		argv.push_back(a.data());
	argv.push_back(nullptr);

	pid_t pid = fork();
	if(pid < 0) {
		close(pipefd[0]);
		close(pipefd[1]);
		out_error = "fork() failed for edopbot sidecar";
		return false;
	}
	if(pid == 0) {
		setpgid(0, 0);
		dup2(pipefd[1], STDOUT_FILENO);
		dup2(pipefd[1], STDERR_FILENO);
		close(pipefd[0]);
		close(pipefd[1]);
		execvp(argv[0], argv.data());
		_exit(127);
	}
	close(pipefd[1]);
	child_pgid_ = static_cast<int>(pid);
	pipe_read_fd_ = pipefd[0];
	running_.store(true);

	reader_thread_ = std::thread([this, fd = pipefd[0]]() {
		char buf[1024];
		std::string pending;
		ssize_t n = 0;
		while((n = read(fd, buf, sizeof(buf))) > 0) {
			pending.append(buf, static_cast<size_t>(n));
			size_t nl = 0;
			while((nl = pending.find('\n')) != std::string::npos) {
				std::string line = pending.substr(0, nl);
				if(!line.empty() && line.back() == '\r') line.pop_back();
				pending.erase(0, nl + 1);
				AppendLog(line);
			}
		}
		if(!pending.empty())
			AppendLog(pending);
		running_.store(false);
	});
	return true;
#endif
}

void EdopbotManager::StopBot() {
#if defined(_WIN32)
	if(job_handle_) {
		CloseHandle(static_cast<HANDLE>(job_handle_));
		job_handle_ = nullptr;
	}
	if(proc_handle_) {
		TerminateProcess(static_cast<HANDLE>(proc_handle_), 0);
		WaitForSingleObject(static_cast<HANDLE>(proc_handle_), 1000);
		CloseHandle(static_cast<HANDLE>(proc_handle_));
		proc_handle_ = nullptr;
	}
	if(pipe_read_) {
		CancelIoEx(static_cast<HANDLE>(pipe_read_), nullptr);
		CloseHandle(static_cast<HANDLE>(pipe_read_));
		pipe_read_ = nullptr;
	}
#else
	if(child_pgid_ > 0) {
		kill(-static_cast<pid_t>(child_pgid_), SIGTERM);
		int status = 0;
		waitpid(static_cast<pid_t>(child_pgid_), &status, WNOHANG);
		child_pgid_ = -1;
	}
	if(pipe_read_fd_ >= 0) {
		close(pipe_read_fd_);
		pipe_read_fd_ = -1;
	}
#endif
	if(reader_thread_.joinable())
		reader_thread_.join();
	running_.store(false);
}

void EdopbotManager::TriggerBackgroundIndexIfNeeded() {
	bool expected = false;
	if(!indexing_.compare_exchange_strong(expected, true))
		return;
	const auto paths = ResolveLiveAssetPaths();
	if(paths.indexer_exe.empty() || paths.cdb_path.empty() || paths.scripts_dir.empty()) {
		indexing_.store(false);
		return;
	}

	std::error_code ec;
	auto cdb_time = fs::last_write_time(Utils::ToUTF8IfNeeded(paths.cdb_path), ec);
	bool needs_index = true;
	if(!ec && fs::exists(Utils::ToUTF8IfNeeded(paths.index_db), ec)) {
		auto idx_time = fs::last_write_time(Utils::ToUTF8IfNeeded(paths.index_db), ec);
		if(!ec && idx_time >= cdb_time)
			needs_index = false;
	}
	if(!needs_index) {
		indexing_.store(false);
		return;
	}

	if(indexer_thread_.joinable())
		indexer_thread_.join();

	indexer_thread_ = std::thread([this, paths]() {
#if defined(_WIN32)
		std::wstring cmdline = QuoteWinArg(Utils::ToUnicodeIfNeeded(paths.indexer_exe)) +
			L" -cdb " + QuoteWinArg(Utils::ToUnicodeIfNeeded(paths.cdb_path)) +
			L" -scripts " + QuoteWinArg(Utils::ToUnicodeIfNeeded(paths.scripts_dir)) +
			L" -out " + QuoteWinArg(Utils::ToUnicodeIfNeeded(paths.index_db));
		STARTUPINFOW si{};
		si.cb = sizeof(si);
		PROCESS_INFORMATION pi{};
		if(CreateProcessW(nullptr, cmdline.data(), nullptr, nullptr, FALSE, CREATE_NO_WINDOW, nullptr, nullptr, &si, &pi)) {
			WaitForSingleObject(pi.hProcess, INFINITE);
			CloseHandle(pi.hThread);
			CloseHandle(pi.hProcess);
		}
#else
		pid_t pid = fork();
		if(pid == 0) {
			std::string exe = Utils::ToUTF8IfNeeded(paths.indexer_exe);
			std::string cdb = Utils::ToUTF8IfNeeded(paths.cdb_path);
			std::string scr = Utils::ToUTF8IfNeeded(paths.scripts_dir);
			std::string out = Utils::ToUTF8IfNeeded(paths.index_db);
			char* argv[] = { exe.data(), (char*)"-cdb", cdb.data(), (char*)"-scripts", scr.data(), (char*)"-out", out.data(), nullptr };
			execvp(argv[0], argv);
			_exit(127);
		} else if(pid > 0) {
			int st = 0;
			waitpid(pid, &st, 0);
		}
#endif
		indexing_.store(false);
	});
}

static bool RunProcessAndCapture(const std::vector<std::wstring>& args, std::string& out_output, int& out_exit_code) {
	out_output.clear();
	out_exit_code = -1;
#if defined(_WIN32)
	SECURITY_ATTRIBUTES sa{};
	sa.nLength = sizeof(sa);
	sa.bInheritHandle = TRUE;
	HANDLE hRead = nullptr, hWrite = nullptr;
	if(!CreatePipe(&hRead, &hWrite, &sa, 0)) {
		out_output = "Failed to create output pipe.";
		return false;
	}
	SetHandleInformation(hRead, HANDLE_FLAG_INHERIT, 0);

	std::wstring cmdline;
	for(size_t i = 0; i < args.size(); ++i) {
		if(i > 0) cmdline.push_back(L' ');
		cmdline.append(QuoteWinArg(args[i]));
	}

	STARTUPINFOW si{};
	si.cb = sizeof(si);
	si.dwFlags = STARTF_USESTDHANDLES;
	si.hStdOutput = hWrite;
	si.hStdError = hWrite;
	si.hStdInput = nullptr;

	PROCESS_INFORMATION pi{};
	BOOL ok = CreateProcessW(nullptr, cmdline.data(), nullptr, nullptr, TRUE, CREATE_NO_WINDOW, nullptr, nullptr, &si, &pi);
	CloseHandle(hWrite);
	if(!ok) {
		CloseHandle(hRead);
		out_output = epro::format("Failed to start process (Win32 error {}).", GetLastError());
		return false;
	}

	char buf[2048];
	DWORD bytesRead = 0;
	while(ReadFile(hRead, buf, sizeof(buf), &bytesRead, nullptr) && bytesRead > 0) {
		out_output.append(buf, bytesRead);
	}
	WaitForSingleObject(pi.hProcess, 180000);
	DWORD code = 1;
	GetExitCodeProcess(pi.hProcess, &code);
	out_exit_code = static_cast<int>(code);
	CloseHandle(pi.hThread);
	CloseHandle(pi.hProcess);
	CloseHandle(hRead);
	return out_exit_code == 0;
#else
	int pipefd[2];
	if(pipe(pipefd) != 0) {
		out_output = "Failed to create output pipe.";
		return false;
	}
	std::vector<std::string> utf8_args;
	utf8_args.reserve(args.size());
	for(const auto& a : args)
		utf8_args.push_back(BufferIO::EncodeUTF8(a));
	std::vector<char*> argv;
	argv.reserve(utf8_args.size() + 1);
	for(auto& s : utf8_args)
		argv.push_back(s.data());
	argv.push_back(nullptr);

	pid_t pid = fork();
	if(pid < 0) {
		close(pipefd[0]);
		close(pipefd[1]);
		out_output = "fork() failed.";
		return false;
	}
	if(pid == 0) {
		dup2(pipefd[1], STDOUT_FILENO);
		dup2(pipefd[1], STDERR_FILENO);
		close(pipefd[0]);
		close(pipefd[1]);
		execvp(argv[0], argv.data());
		_exit(127);
	}
	close(pipefd[1]);
	char buf[2048];
	ssize_t n = 0;
	while((n = read(pipefd[0], buf, sizeof(buf))) > 0) {
		out_output.append(buf, static_cast<size_t>(n));
	}
	close(pipefd[0]);
	int st = 0;
	waitpid(pid, &st, 0);
	out_exit_code = WIFEXITED(st) ? WEXITSTATUS(st) : -1;
	return out_exit_code == 0;
#endif
}

bool EdopbotManager::IsDeckOptRunning() const {
	return deckopt_running_.load();
}

std::string EdopbotManager::GetDeckOptStatus() const {
	std::lock_guard<std::mutex> lk(deckopt_mtx_);
	return deckopt_status_;
}

bool EdopbotManager::PollDeckOptResult(DeckOptResult& out_res) {
	std::lock_guard<std::mutex> lk(deckopt_mtx_);
	if(!deckopt_has_result_)
		return false;
	out_res = std::move(deckopt_result_);
	deckopt_has_result_ = false;
	return true;
}

std::vector<std::wstring> EdopbotManager::GetDeckTypePresets(const std::string& format) {
	std::vector<std::wstring> out;
	const auto paths = ResolveLiveAssetPaths();
	if(paths.deckopt_exe.empty())
		return out;
	std::vector<std::wstring> args = {
		Utils::ToUnicodeIfNeeded(paths.deckopt_exe),
		L"-list-deck-types",
		L"-format", BufferIO::DecodeUTF8(format.empty() ? "ocg" : format)
	};
	if(!paths.lflists_dir.empty()) {
		args.push_back(L"-lflists");
		args.push_back(Utils::ToUnicodeIfNeeded(paths.lflists_dir));
	}
	std::string text;
	int code = 0;
	if(!RunProcessAndCapture(args, text, code) || text.empty())
		return out;

	std::istringstream iss(text);
	std::string line;
	while(std::getline(iss, line)) {
		// Lines look like: "   1. Blue-Eyes                     TCG=  5  OCG= 12 ..."
		// Strictly require optional whitespace + digits before ". " so footer lines like
		// "... (280 total deck-types in offline catalog; ...)" are never treated as presets.
		auto dot = line.find(". ");
		if(dot == std::string::npos || dot == 0 || dot > 8)
			continue;
		bool valid_prefix = true;
		bool has_digit = false;
		for(size_t i = 0; i < dot; ++i) {
			unsigned char c = static_cast<unsigned char>(line[i]);
			if(c >= '0' && c <= '9') {
				has_digit = true;
			} else if(c != ' ' && c != '\t') {
				valid_prefix = false;
				break;
			}
		}
		if(!valid_prefix || !has_digit)
			continue;
		std::string rest = line.substr(dot + 2);
		// Name ends before double space or TCG=/MDPwr=
		auto end = rest.find("  ");
		if(end != std::string::npos)
			rest.resize(end);
		while(!rest.empty() && (rest.back() == ' ' || rest.back() == '\t' || rest.back() == '\r'))
			rest.pop_back();
		if(!rest.empty() && rest.front() != '(')
			out.push_back(BufferIO::DecodeUTF8(rest));
	}
	return out;
}

bool EdopbotManager::StartDeckOptJob(const DeckOptRequest& req, std::string& out_error) {
	if(deckopt_running_.load()) {
		out_error = "A deckopt job is already running.";
		return false;
	}
	const auto paths = ResolveLiveAssetPaths();
	if(paths.deckopt_exe.empty()) {
		out_error = "deckopt binary not found under ./sidecars/edopbot/ or ./runtime/sidecars/edopbot/";
		return false;
	}
	if(paths.cdb_path.empty()) {
		out_error = "cards.cdb not found yet. Wait for Project Ignis repository sync to finish.";
		return false;
	}

	if(deckopt_thread_.joinable())
		deckopt_thread_.join();

	{
		std::lock_guard<std::mutex> lk(deckopt_mtx_);
		deckopt_has_result_ = false;
		deckopt_status_ = "Starting edopbot deckopt...";
	}
	deckopt_running_.store(true);

	deckopt_thread_ = std::thread([this, req, paths]() {
		DeckOptResult res;
		auto set_status = [this](std::string s) {
			std::lock_guard<std::mutex> lk(deckopt_mtx_);
			deckopt_status_ = std::move(s);
		};

		// 1. Ensure card_index.db exists before calling deckopt.
		std::error_code ec;
		if(!fs::exists(Utils::ToUTF8IfNeeded(paths.index_db), ec) || fs::file_size(Utils::ToUTF8IfNeeded(paths.index_db), ec) < 4096) {
			if(!paths.indexer_exe.empty() && !paths.scripts_dir.empty()) {
				set_status("Building card_index.db (first-time index, please wait)...");
				std::vector<std::wstring> idx_args = {
					Utils::ToUnicodeIfNeeded(paths.indexer_exe),
					L"-cdb", Utils::ToUnicodeIfNeeded(paths.cdb_path),
					L"-scripts", Utils::ToUnicodeIfNeeded(paths.scripts_dir),
					L"-out", Utils::ToUnicodeIfNeeded(paths.index_db)
				};
				std::string idx_out;
				int idx_code = 0;
				if(!RunProcessAndCapture(idx_args, idx_out, idx_code)) {
					res.success = false;
					res.report_text = "Failed building card_index.db:\n" + idx_out;
					std::lock_guard<std::mutex> lk(deckopt_mtx_);
					deckopt_result_ = std::move(res);
					deckopt_has_result_ = true;
					deckopt_running_.store(false);
					return;
				}
			}
		}

		// 2. Build deckopt CLI invocation.
		std::vector<std::wstring> args;
		args.push_back(Utils::ToUnicodeIfNeeded(paths.deckopt_exe));
		args.push_back(L"-index");
		args.push_back(Utils::ToUnicodeIfNeeded(paths.index_db));
		args.push_back(L"-cdb");
		args.push_back(Utils::ToUnicodeIfNeeded(paths.cdb_path));
		if(!paths.ja_cdb_path.empty()) {
			args.push_back(L"-cdb-ja");
			args.push_back(Utils::ToUnicodeIfNeeded(paths.ja_cdb_path));
		}
		if(Utils::FileExists(EPRO_TEXT("./config/strings.conf"))) {
			args.push_back(L"-strings-en");
			args.push_back(L"./config/strings.conf");
		}
		if(Utils::FileExists(EPRO_TEXT("./config/languages/ja/strings.conf"))) {
			args.push_back(L"-strings-ja");
			args.push_back(L"./config/languages/ja/strings.conf");
		}
		if(!paths.scripts_dir.empty()) {
			args.push_back(L"-scripts");
			args.push_back(Utils::ToUnicodeIfNeeded(paths.scripts_dir));
		}
		if(!paths.lflists_dir.empty()) {
			args.push_back(L"-lflists");
			args.push_back(Utils::ToUnicodeIfNeeded(paths.lflists_dir));
		}
		args.push_back(L"-format");
		args.push_back(BufferIO::DecodeUTF8(req.format.empty() ? "ocg" : req.format));
		args.push_back(L"-sim-hands");
		args.push_back(std::to_wstring(std::max(0, req.sim_hands)));
		args.push_back(L"-target-size");
		args.push_back(std::to_wstring(std::clamp(req.target_size, 40, 60)));
		args.push_back(L"-side-size");
		args.push_back(std::to_wstring(std::clamp(req.side_size, 0, 15)));

		auto sanitize_deck_name = [](const std::wstring& raw) -> std::wstring {
			std::wstring out;
			out.reserve(raw.size());
			bool last_space = true;
			for(wchar_t ch : raw) {
				if(ch == L'\\' || ch == L'/' || ch == L':' || ch == L'*' ||
				   ch == L'?' || ch == L'"' || ch == L'<' || ch == L'>' || ch == L'|') {
					if(!last_space) {
						out.push_back(L' ');
						last_space = true;
					}
					continue;
				}
				if(ch == L' ' || ch == L'\t' || ch == L'\r' || ch == L'\n') {
					if(!last_space) {
						out.push_back(L' ');
						last_space = true;
					}
					continue;
				}
				out.push_back(ch);
				last_space = false;
			}
			while(!out.empty() && (out.back() == L' ' || out.back() == L'.'))
				out.pop_back();
			return out;
		};

		const std::string brew_dir = "./config/deckopt_brew";
		switch(req.action) {
		case DeckOptAction::ANALYZE:
			set_status("Analyzing deck consistency & simulating Turn-1 hands...");
			args.push_back(L"-deck");
			args.push_back(Utils::ToUnicodeIfNeeded(req.input_ydk));
			res.load_output_deck = false;
			break;
		case DeckOptAction::OPTIMIZE:
			set_status("Running GA + hill-climbing ratio optimizer...");
			args.push_back(L"-deck");
			args.push_back(Utils::ToUnicodeIfNeeded(req.input_ydk));
			args.push_back(L"-optimize");
			args.push_back(L"-out");
			args.push_back(Utils::ToUnicodeIfNeeded(req.output_ydk));
			res.load_output_deck = true;
			res.output_ydk = req.output_ydk;
			break;
		case DeckOptAction::AUTOBUILD:
			set_status("Auto-building banlist-legal deck...");
			args.push_back(L"-autobuild");
			args.push_back(req.query);
			if(req.optimize)
				args.push_back(L"-optimize");
			args.push_back(L"-out");
			args.push_back(Utils::ToUnicodeIfNeeded(req.output_ydk));
			res.load_output_deck = true;
			res.output_ydk = req.output_ydk;
			res.suggested_deck_name = sanitize_deck_name(req.query);
			if(res.suggested_deck_name.empty())
				res.suggested_deck_name = L"AI Auto-Build";
			break;
		case DeckOptAction::AUTOBUILD_FROM_DECK:
			set_status("Auto-completing current deck around seed cards...");
			args.push_back(L"-deck");
			args.push_back(Utils::ToUnicodeIfNeeded(req.input_ydk));
			args.push_back(L"-autobuild-from-deck");
			if(req.optimize)
				args.push_back(L"-optimize");
			args.push_back(L"-out");
			args.push_back(Utils::ToUnicodeIfNeeded(req.output_ydk));
			res.load_output_deck = true;
			res.output_ydk = req.output_ydk;
			break;
		case DeckOptAction::BREW:
			set_status("Brewing off-meta hybrid deck via CardInteractionGraph...");
			fs::remove_all(brew_dir, ec);
			fs::create_directories(brew_dir, ec);
			args.push_back(L"-brew");
			if(!req.query.empty()) {
				args.push_back(L"-brew-seed-card");
				args.push_back(req.query);
			}
			args.push_back(L"-brew-count");
			args.push_back(L"3");
			args.push_back(L"-brew-out");
			args.push_back(BufferIO::DecodeUTF8(brew_dir));
			if(req.optimize)
				args.push_back(L"-optimize");
			res.load_output_deck = true;
			res.suggested_deck_name = sanitize_deck_name(req.query.empty() ? L"AI Brew" : (req.query + L" Brew"));
			if(res.suggested_deck_name.empty())
				res.suggested_deck_name = L"AI Brew";
			break;
		}

		int exit_code = 0;
		res.success = RunProcessAndCapture(args, res.report_text, exit_code);
		if(res.success && req.action == DeckOptAction::BREW) {
			// Pick the top brewed .ydk file to load directly into the Deck Editor
			for(auto& entry : fs::directory_iterator(brew_dir, ec)) {
				if(entry.is_regular_file(ec) && entry.path().extension() == ".ydk") {
					res.output_ydk = Utils::ToPathString(entry.path().string());
					auto stem = sanitize_deck_name(entry.path().stem().wstring());
					if(!stem.empty())
						res.suggested_deck_name = std::move(stem);
					break;
				}
			}
		}

		std::lock_guard<std::mutex> lk(deckopt_mtx_);
		deckopt_result_ = std::move(res);
		deckopt_has_result_ = true;
		deckopt_status_.clear();
		deckopt_running_.store(false);
	});
	return true;
}

bool EdopbotManager::LaunchDeckOptWebUI(std::string& out_url, std::string& out_error) {
	const auto paths = ResolveLiveAssetPaths();
	if(paths.deckopt_exe.empty()) {
		out_error = "deckopt binary not found under ./sidecars/edopbot/ or ./runtime/sidecars/edopbot/";
		return false;
	}
	const std::string addr = "127.0.0.1:18392";
	out_url = "http://" + addr;

#if defined(_WIN32)
	if(!webui_proc_handle_ || WaitForSingleObject(static_cast<HANDLE>(webui_proc_handle_), 0) != WAIT_TIMEOUT) {
		StopDeckOptWebUI();
		std::vector<std::wstring> args = {
			Utils::ToUnicodeIfNeeded(paths.deckopt_exe),
			L"-serve", BufferIO::DecodeUTF8(addr),
			L"-index", Utils::ToUnicodeIfNeeded(paths.index_db),
			L"-pics", L"./pics"
		};
		if(!paths.cdb_path.empty()) {
			args.push_back(L"-cdb");
			args.push_back(Utils::ToUnicodeIfNeeded(paths.cdb_path));
		}
		if(!paths.ja_cdb_path.empty()) {
			args.push_back(L"-cdb-ja");
			args.push_back(Utils::ToUnicodeIfNeeded(paths.ja_cdb_path));
		}
		if(Utils::FileExists(EPRO_TEXT("./config/strings.conf"))) {
			args.push_back(L"-strings-en");
			args.push_back(L"./config/strings.conf");
		}
		if(Utils::FileExists(EPRO_TEXT("./config/languages/ja/strings.conf"))) {
			args.push_back(L"-strings-ja");
			args.push_back(L"./config/languages/ja/strings.conf");
		}
		if(!paths.scripts_dir.empty()) {
			args.push_back(L"-scripts");
			args.push_back(Utils::ToUnicodeIfNeeded(paths.scripts_dir));
		}
		if(!paths.lflists_dir.empty()) {
			args.push_back(L"-lflists");
			args.push_back(Utils::ToUnicodeIfNeeded(paths.lflists_dir));
		}

		HANDLE job = CreateJobObjectW(nullptr, nullptr);
		if(job) {
			JOBOBJECT_EXTENDED_LIMIT_INFORMATION jeli{};
			jeli.BasicLimitInformation.LimitFlags = JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE;
			SetInformationJobObject(job, JobObjectExtendedLimitInformation, &jeli, sizeof(jeli));
		}
		std::wstring cmdline;
		for(size_t i = 0; i < args.size(); ++i) {
			if(i > 0) cmdline.push_back(L' ');
			cmdline.append(QuoteWinArg(args[i]));
		}
		STARTUPINFOW si{};
		si.cb = sizeof(si);
		PROCESS_INFORMATION pi{};
		BOOL ok = CreateProcessW(nullptr, cmdline.data(), nullptr, nullptr, FALSE, CREATE_NO_WINDOW | CREATE_SUSPENDED, nullptr, nullptr, &si, &pi);
		if(!ok) {
			if(job) CloseHandle(job);
			out_error = epro::format("Failed starting deckopt Web UI (Win32 error {}).", GetLastError());
			return false;
		}
		if(job) AssignProcessToJobObject(job, pi.hProcess);
		ResumeThread(pi.hThread);
		CloseHandle(pi.hThread);
		webui_job_handle_ = job;
		webui_proc_handle_ = pi.hProcess;
	}
	if(HMODULE hShell = LoadLibraryW(L"shell32.dll")) {
		using ShellExecFn = HINSTANCE(WINAPI*)(HWND, LPCWSTR, LPCWSTR, LPCWSTR, LPCWSTR, INT);
		auto fn = reinterpret_cast<ShellExecFn>(reinterpret_cast<void*>(GetProcAddress(hShell, "ShellExecuteW")));
		if(fn) {
			auto wurl = BufferIO::DecodeUTF8(out_url);
			fn(nullptr, L"open", wurl.c_str(), nullptr, nullptr, SW_SHOWNORMAL);
		}
		FreeLibrary(hShell);
	}
	return true;
#else
	if(webui_pgid_ <= 0) {
		pid_t pid = fork();
		if(pid == 0) {
			setpgid(0, 0);
			std::string exe = Utils::ToUTF8IfNeeded(paths.deckopt_exe);
			std::string idx = Utils::ToUTF8IfNeeded(paths.index_db);
			std::string cdb = Utils::ToUTF8IfNeeded(paths.cdb_path);
			std::string scr = Utils::ToUTF8IfNeeded(paths.scripts_dir);
			std::string lf = Utils::ToUTF8IfNeeded(paths.lflists_dir);
			std::vector<char*> argv = { exe.data(), (char*)"-serve", const_cast<char*>(addr.data()), (char*)"-index", idx.data(), (char*)"-pics", (char*)"./pics" };
			if(!cdb.empty()) { argv.push_back((char*)"-cdb"); argv.push_back(cdb.data()); }
			if(!scr.empty()) { argv.push_back((char*)"-scripts"); argv.push_back(scr.data()); }
			if(!lf.empty()) { argv.push_back((char*)"-lflists"); argv.push_back(lf.data()); }
			argv.push_back(nullptr);
			execvp(argv[0], argv.data());
			_exit(127);
		} else if(pid > 0) {
			webui_pgid_ = static_cast<int>(pid);
		}
	}
	return true;
#endif
}

void EdopbotManager::StopDeckOptWebUI() {
#if defined(_WIN32)
	if(webui_job_handle_) {
		CloseHandle(static_cast<HANDLE>(webui_job_handle_));
		webui_job_handle_ = nullptr;
	}
	if(webui_proc_handle_) {
		TerminateProcess(static_cast<HANDLE>(webui_proc_handle_), 0);
		WaitForSingleObject(static_cast<HANDLE>(webui_proc_handle_), 500);
		CloseHandle(static_cast<HANDLE>(webui_proc_handle_));
		webui_proc_handle_ = nullptr;
	}
#else
	if(webui_pgid_ > 0) {
		kill(-static_cast<pid_t>(webui_pgid_), SIGTERM);
		int st = 0;
		waitpid(static_cast<pid_t>(webui_pgid_), &st, WNOHANG);
		webui_pgid_ = -1;
	}
#endif
}

} // namespace ygo
