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
		EPRO_TEXT("./edopbot/edopbot.exe"),
		EPRO_TEXT("./edopbot.exe")
	});
	p.indexer_exe = FindFirstExisting({
		EPRO_TEXT("./sidecars/edopbot/indexer.exe"),
		EPRO_TEXT("./edopbot/indexer.exe"),
		EPRO_TEXT("./indexer.exe")
	});
#else
	p.bot_exe = FindFirstExisting({
		EPRO_TEXT("./sidecars/edopbot/edopbot"),
		EPRO_TEXT("./edopbot/edopbot"),
		EPRO_TEXT("./edopbot")
	});
	p.indexer_exe = FindFirstExisting({
		EPRO_TEXT("./sidecars/edopbot/indexer"),
		EPRO_TEXT("./edopbot/indexer"),
		EPRO_TEXT("./indexer")
	});
#endif

	// Point directly at EDOPro's live repositories/ without duplicating card DBs
	p.cdb_path = FindFirstExisting({
		EPRO_TEXT("./repositories/delta-bagooska/cards.cdb"),
		EPRO_TEXT("./repositories/cards/cards.cdb"),
		EPRO_TEXT("./cards.cdb")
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

	p.scripts_dir = FindFirstExistingDir({
		EPRO_TEXT("./repositories/delta-bagooska/script"),
		EPRO_TEXT("./repositories/scripts"),
		EPRO_TEXT("./repositories/CardScripts"),
		EPRO_TEXT("./script")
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
	}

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

} // namespace ygo
