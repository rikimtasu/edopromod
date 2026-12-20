#include "server_pinger.h"

#include <chrono>
#include <cmath>
#include <cstring>

#if defined(_WIN32)
#define WIN32_LEAN_AND_MEAN
#include <winsock2.h>
#include <ws2tcpip.h>
#else
#include <cerrno>
#include <fcntl.h>
#include <netdb.h>
#include <sys/select.h>
#include <sys/socket.h>
#include <sys/types.h>
#include <unistd.h>
#endif

namespace ygo {

ServerPinger gServerPinger;

ServerPinger::ServerPinger() = default;

ServerPinger::~ServerPinger() {
	Stop();
}

void ServerPinger::SetTargets(std::vector<ServerPingTarget> targets) {
	{
		std::lock_guard<std::mutex> lk(mtx_);
		targets_ = std::move(targets);
		states_.assign(targets_.size(), RingState{});
		probe_now_ = true;
		if(!worker_.joinable() && !targets_.empty()) {
			stop_ = false;
			worker_ = std::thread(&ServerPinger::WorkerLoop, this);
		}
	}
	cv_.notify_one();
}

void ServerPinger::SetActive(bool lobby_open, bool in_duel) {
	bool notify = false;
	{
		std::lock_guard<std::mutex> lk(mtx_);
		if(lobby_open_ != lobby_open || in_duel_ != in_duel) {
			lobby_open_ = lobby_open;
			in_duel_ = in_duel;
			if(lobby_open_ && !in_duel_) {
				probe_now_ = true;
				notify = true;
			}
		}
	}
	if(notify)
		cv_.notify_one();
}

void ServerPinger::RequestImmediateProbe() {
	{
		std::lock_guard<std::mutex> lk(mtx_);
		probe_now_ = true;
	}
	cv_.notify_one();
}

void ServerPinger::Stop() {
	{
		std::lock_guard<std::mutex> lk(mtx_);
		stop_ = true;
	}
	cv_.notify_all();
	if(worker_.joinable())
		worker_.join();
}

void ServerPinger::RecordHttpTtfb(size_t index, double ttfb_ms) {
	std::lock_guard<std::mutex> lk(mtx_);
	if(index < states_.size()) {
		states_[index].metrics.http_ttfb_ms = ttfb_ms;
	}
}

ServerPingMetrics ServerPinger::GetMetrics(size_t index) const {
	std::lock_guard<std::mutex> lk(mtx_);
	if(index < states_.size())
		return states_[index].metrics;
	return {};
}

std::vector<ServerPingMetrics> ServerPinger::GetSnapshot() const {
	std::lock_guard<std::mutex> lk(mtx_);
	std::vector<ServerPingMetrics> out;
	out.reserve(states_.size());
	for(const auto& s : states_)
		out.push_back(s.metrics);
	return out;
}

void ServerPinger::RecordSampleLocked(RingState& st, double rtt_ms) {
	st.metrics.measured = true;
	if(rtt_ms < 0.0) {
		st.metrics.reachable = false;
		st.metrics.ewma_rtt_ms = -1.0;
		return;
	}
	st.metrics.reachable = true;
	st.samples[st.write_pos] = rtt_ms;
	st.write_pos = (st.write_pos + 1) % st.samples.size();
	if(st.count < st.samples.size())
		++st.count;

	if(st.metrics.ewma_rtt_ms < 0.0)
		st.metrics.ewma_rtt_ms = rtt_ms;
	else
		st.metrics.ewma_rtt_ms = 0.35 * rtt_ms + 0.65 * st.metrics.ewma_rtt_ms;

	// Jitter = mean |s[i] - s[i-1]| across chronological ring buffer samples
	if(st.count >= 2) {
		double sum_diff = 0.0;
		const size_t start = (st.count == st.samples.size()) ? st.write_pos : 0;
		for(size_t i = 1; i < st.count; ++i) {
			double a = st.samples[(start + i - 1) % st.samples.size()];
			double b = st.samples[(start + i) % st.samples.size()];
			sum_diff += std::abs(b - a);
		}
		st.metrics.jitter_ms = sum_diff / static_cast<double>(st.count - 1);
	} else {
		st.metrics.jitter_ms = 0.0;
	}
}

double ServerPinger::ProbeTcpConnectRttMs(const std::string& host, uint16_t port, int timeout_ms) {
	if(host.empty() || port == 0)
		return -1.0;

	addrinfo hints{};
	hints.ai_family = AF_UNSPEC;
	hints.ai_socktype = SOCK_STREAM;
	hints.ai_protocol = IPPROTO_TCP;

	addrinfo* res = nullptr;
	std::string port_str = std::to_string(port);
	if(getaddrinfo(host.c_str(), port_str.c_str(), &hints, &res) != 0 || !res)
		return -1.0;

	double rtt_ms = -1.0;
	for(addrinfo* rp = res; rp != nullptr; rp = rp->ai_next) {
#if defined(_WIN32)
		SOCKET sock = socket(rp->ai_family, rp->ai_socktype, rp->ai_protocol);
		if(sock == INVALID_SOCKET)
			continue;
		u_long nonblock = 1;
		ioctlsocket(sock, FIONBIO, &nonblock);
#else
		int sock = socket(rp->ai_family, rp->ai_socktype, rp->ai_protocol);
		if(sock < 0)
			continue;
		int flags = fcntl(sock, F_GETFL, 0);
		fcntl(sock, F_SETFL, flags | O_NONBLOCK);
#endif
		auto t0 = std::chrono::steady_clock::now();
		int rc = connect(sock, rp->ai_addr, static_cast<int>(rp->ai_addrlen));
		bool connected = false;
		if(rc == 0) {
			connected = true;
		} else {
#if defined(_WIN32)
			int err = WSAGetLastError();
			bool in_progress = (err == WSAEWOULDBLOCK || err == WSAEINPROGRESS);
#else
			bool in_progress = (errno == EINPROGRESS || errno == EWOULDBLOCK);
#endif
			if(in_progress) {
				fd_set wfds;
				FD_ZERO(&wfds);
				FD_SET(sock, &wfds);
				timeval tv{};
				tv.tv_sec = timeout_ms / 1000;
				tv.tv_usec = (timeout_ms % 1000) * 1000;
#if defined(_WIN32)
				int sel = select(0, nullptr, &wfds, nullptr, &tv);
#else
				int sel = select(sock + 1, nullptr, &wfds, nullptr, &tv);
#endif
				if(sel > 0 && FD_ISSET(sock, &wfds)) {
					int so_err = 0;
#if defined(_WIN32)
					int so_len = sizeof(so_err);
					if(getsockopt(sock, SOL_SOCKET, SO_ERROR, reinterpret_cast<char*>(&so_err), &so_len) == 0 && so_err == 0)
						connected = true;
#else
					socklen_t so_len = sizeof(so_err);
					if(getsockopt(sock, SOL_SOCKET, SO_ERROR, &so_err, &so_len) == 0 && so_err == 0)
						connected = true;
#endif
				}
			}
		}
		auto t1 = std::chrono::steady_clock::now();
#if defined(_WIN32)
		closesocket(sock);
#else
		close(sock);
#endif
		if(connected) {
			rtt_ms = std::chrono::duration<double, std::milli>(t1 - t0).count();
			break;
		}
	}

	freeaddrinfo(res);
	return rtt_ms;
}

void ServerPinger::WorkerLoop() {
	while(true) {
		std::vector<ServerPingTarget> local_targets;
		{
			std::unique_lock<std::mutex> lk(mtx_);
			cv_.wait_for(lk, std::chrono::seconds(20), [this]() {
				return stop_ || (probe_now_ && lobby_open_ && !in_duel_);
			});
			if(stop_)
				break;
			if(!lobby_open_ || in_duel_)
				continue;
			probe_now_ = false;
			local_targets = targets_;
		}

		for(size_t i = 0; i < local_targets.size(); ++i) {
			{
				std::lock_guard<std::mutex> lk(mtx_);
				if(stop_ || !lobby_open_ || in_duel_)
					break;
			}
			double rtt = ProbeTcpConnectRttMs(local_targets[i].address, local_targets[i].port, 2500);
			{
				std::lock_guard<std::mutex> lk(mtx_);
				if(i < states_.size() && targets_.size() == local_targets.size()) {
					RecordSampleLocked(states_[i], rtt);
				}
			}
		}
	}
}

} // namespace ygo
