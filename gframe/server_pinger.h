#ifndef SERVER_PINGER_H
#define SERVER_PINGER_H

#include <array>
#include <atomic>
#include <condition_variable>
#include <cstdint>
#include <mutex>
#include <string>
#include <thread>
#include <vector>

namespace ygo {

struct ServerPingTarget {
	std::string address;
	uint16_t port = 0;
};

struct ServerPingMetrics {
	double ewma_rtt_ms = -1.0;   // < 0 means unknown/timeout
	double jitter_ms = 0.0;
	double http_ttfb_ms = -1.0;  // < 0 means not measured yet
	bool reachable = false;
	bool measured = false;
};

// Single background thread non-blocking TCP RTT + jitter + HTTP TTFB monitor.
// Publishes thread-safe snapshots read ONLY by the main render thread.
class ServerPinger {
public:
	ServerPinger();
	~ServerPinger();

	ServerPinger(const ServerPinger&) = delete;
	ServerPinger& operator=(const ServerPinger&) = delete;

	void SetTargets(std::vector<ServerPingTarget> targets);
	void SetActive(bool lobby_open, bool in_duel);
	void RequestImmediateProbe();
	void Stop();

	// Called from room-list fetch thread with CURLINFO_STARTTRANSFER_TIME_T (converted to ms).
	void RecordHttpTtfb(size_t index, double ttfb_ms);

	// Safe snapshot getter for the main GUI render thread.
	ServerPingMetrics GetMetrics(size_t index) const;
	std::vector<ServerPingMetrics> GetSnapshot() const;

	// Measure one non-blocking TCP connect() RTT (ms); returns < 0 on timeout/error.
	static double ProbeTcpConnectRttMs(const std::string& host, uint16_t port, int timeout_ms = 2500);

private:
	struct RingState {
		std::array<double, 5> samples{};
		size_t count = 0;
		size_t write_pos = 0;
		ServerPingMetrics metrics{};
	};

	void WorkerLoop();
	void RecordSampleLocked(RingState& st, double rtt_ms);

	mutable std::mutex mtx_;
	std::condition_variable cv_;
	std::vector<ServerPingTarget> targets_;
	std::vector<RingState> states_;
	bool stop_ = false;
	bool lobby_open_ = false;
	bool in_duel_ = false;
	bool probe_now_ = false;
	std::thread worker_;
};

extern ServerPinger gServerPinger;

} // namespace ygo

#endif // SERVER_PINGER_H
