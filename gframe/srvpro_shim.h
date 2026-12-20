#ifndef SRVPRO_SHIM_H
#define SRVPRO_SHIM_H

#include <cstdint>
#include <string>
#include <string_view>
#include <vector>

namespace ygo {

struct HostInfo;

namespace srvpro {

static constexpr uint16_t PROTO_VER_1351 = 0x1351;
static constexpr uint16_t PROTO_VER_1361 = 0x1361;
static constexpr uint32_t CARD_TYPE_SKILL = 0x8000000u;

struct SessionState {
	uint16_t proto_version = PROTO_VER_1361;
	uint8_t last_prompt_msg = 0;
	uint8_t select_sum_must_count = 0;
	bool select_sum_has_mode = false;
};

struct RuleTokenOptions {
	std::string mode_prefix;   // e.g. "M", "T", "AI", "S"
	int start_lp = 8000;
	int time_limit = 180;
	int master_rule = 5;
	bool custom_rules = false;
	std::string password;      // appended after '$'
};

// Packs srvpro rule tokens + $pass into <= 20 UTF-16 code units (null-padded).
std::string BuildRulePasswordString(const RuleTokenOptions& opts);
void EncodePassUtf16(std::string_view utf8_pass, uint16_t out_pass[20]);

// Outbound CTOS_JOIN_GAME: omits EDOPro's trailing ClientVersion version2 (exact 48 bytes).
std::vector<uint8_t> EncodeJoinGame(uint16_t proto_ver, uint32_t gameid, std::string_view pass_utf8);

// Inbound STOC_JOIN_GAME: unpacks classic 24-byte srvpro HostInfo -> full EDOPro HostInfo
// and maps 1-based lflist index using optional hash table.
bool DecodeJoinGame(const uint8_t* data, size_t len, HostInfo& out_info, const std::vector<uint32_t>& lflist_hashes);

// Outbound CTOS_UPDATE_DECK: validates no Skill cards (0x8000000), packs flat mainc = main + extra.
bool EncodeUpdateDeck(const std::vector<uint32_t>& main_codes,
					  const std::vector<uint32_t>& extra_codes,
					  const std::vector<uint32_t>& side_codes,
					  const std::vector<uint32_t>& main_types,
					  std::vector<uint8_t>& out_payload,
					  std::string& out_error);

// Inbound STOC_GAME_MSG: unpacks 32-bit packed locations -> 10-byte EDOPro structs,
// widens list counts u8 -> u32, and handles pre-0x1361 shifts.
bool TranslateInboundGameMsg(const uint8_t* in, size_t in_len, std::vector<uint8_t>& out, SessionState& state);

// Outbound CTOS_RESPONSE: converts card list responses to [count:u8][idx:u8...],
// prepends forced cards in SELECT_SUM, narrows SELECT_UNSELECT_CARD and ANNOUNCE_RACE (32-bit).
bool TranslateOutboundResponse(const uint8_t* in, size_t in_len, std::vector<uint8_t>& out, const SessionState& state);

// Defensive srvpro /api/getrooms JSON entry parser helpers.
struct ParsedSrvproRoom {
	std::string roomid_str;
	uint32_t roomid_num = 0;
	std::string roomname;
	std::string roomnotes;
	bool needpass = false;
	bool started = false;
	int mode = 0;
	int rule = 0;
	int duel_rule = 5;
	int start_lp = 8000;
	int start_hand = 5;
	int draw_count = 1;
	int time_limit = 180;
	std::vector<std::string> players;
};

// Returns false with descriptive error on HTTP 200 "密码错误" or invalid JSON.
bool ParseSrvproRoomsResponse(const std::string& body, std::vector<ParsedSrvproRoom>& out_rooms, std::string& out_error);

} // namespace srvpro
} // namespace ygo

#endif // SRVPRO_SHIM_H
