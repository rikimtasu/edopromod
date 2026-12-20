#ifndef SERVERLOBBY_H
#define SERVERLOBBY_H

#include "address.h"
#include "config.h"
#include "network.h"
#include <atomic>

namespace ygo {
struct ServerInfo {
	enum Protocol : uint8_t {
		HTTP,
		HTTPS,
	} protocol{ HTTP };
	enum class WireProtocol : uint8_t {
		EDOPRO,
		SRVPRO,
	} wire_protocol{ WireProtocol::EDOPRO };
	enum class RoomListType : uint8_t {
		HTTP_EDOPRO,
		HTTP_SRVPRO,
		WS_SRVPRO,
		PRESET_ONLY,
	} roomlist_type{ RoomListType::HTTP_EDOPRO };
	bool pinned_top{ false };
	uint16_t srvpro_version{ 0x1361 };
	mutable bool resolved{ false };
	std::wstring name;
	std::wstring display_name;
	std::string address;
	std::string roomaddress;
	uint16_t duelport;
	uint16_t roomlistport;
	mutable epro::Host resolved_address;
	const epro::Host& Resolved() const;
	bool IsSrvpro() const { return wire_protocol == WireProtocol::SRVPRO; }
	static WireProtocol ParseWireProtocol(epro::stringview proto) {
		if(proto == "srvpro")
			return WireProtocol::SRVPRO;
		return WireProtocol::EDOPRO;
	}
	static RoomListType ParseRoomListType(epro::stringview rtype, WireProtocol wp) {
		if(rtype == "http_srvpro") return RoomListType::HTTP_SRVPRO;
		if(rtype == "ws_srvpro") return RoomListType::WS_SRVPRO;
		if(rtype == "preset_only") return RoomListType::PRESET_ONLY;
		return (wp == WireProtocol::SRVPRO) ? RoomListType::HTTP_SRVPRO : RoomListType::HTTP_EDOPRO;
	}
	epro::stringview GetProtocolString() const {
		return GetProtocolString(protocol);
	}
	static epro::stringview GetProtocolString(Protocol protocol) {
		switch(protocol) {
		case HTTP:
			return "http";
		case HTTPS:
			return "https";
		default:
			unreachable();
		}
	}
	static Protocol GetProtocol(epro::stringview protocol) {
		if(protocol == "https")
			return HTTPS;
		return HTTP;
	}
};
struct RoomInfo {
	std::wstring name;
	uint32_t id;
	std::string srvpro_roomid;
	bool started;
	bool locked;
	std::vector<std::wstring> players;
	std::wstring description;
	HostInfo info;
};
class ServerLobby {
public:
	static std::vector<RoomInfo> roomsVector;
	static std::vector<ServerInfo> serversVector;
	static bool IsKnownHost(epro::Host host);
	static void RefreshRooms();
	static bool HasRefreshedRooms();
	static void GetRoomsThread();
	static void FillOnlineRooms();
	static void JoinServer(bool host);
	static std::atomic_bool is_refreshing;
	static std::atomic_bool has_refreshed;
};
//extern ServerLobby serverLobby;
}
#endif //SERVERLOBBY_H
