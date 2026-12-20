#include "srvpro_shim.h"
#include "network.h"
#include "ocgapi_constants.h"
#include <nlohmann/json.hpp>

#include <algorithm>
#include <cstring>

namespace ygo {
namespace srvpro {

namespace {

class ByteReader {
public:
	ByteReader(const uint8_t* data, size_t len) : data_(data), len_(len) {}
	size_t remaining() const { return len_ - pos_; }
	bool ok() const { return !failed_; }

	uint8_t u8() {
		if(remaining() < 1) { failed_ = true; return 0; }
		return data_[pos_++];
	}
	uint16_t u16() {
		if(remaining() < 2) { failed_ = true; return 0; }
		uint16_t v = static_cast<uint16_t>(data_[pos_]) | (static_cast<uint16_t>(data_[pos_ + 1]) << 8);
		pos_ += 2;
		return v;
	}
	uint32_t u32() {
		if(remaining() < 4) { failed_ = true; return 0; }
		uint32_t v = static_cast<uint32_t>(data_[pos_])
			| (static_cast<uint32_t>(data_[pos_ + 1]) << 8)
			| (static_cast<uint32_t>(data_[pos_ + 2]) << 16)
			| (static_cast<uint32_t>(data_[pos_ + 3]) << 24);
		pos_ += 4;
		return v;
	}
	uint64_t u64() {
		uint64_t lo = u32();
		uint64_t hi = u32();
		return lo | (hi << 32);
	}
	void copy_rest(std::vector<uint8_t>& out) {
		if(pos_ < len_)
			out.insert(out.end(), data_ + pos_, data_ + len_);
		pos_ = len_;
	}

private:
	const uint8_t* data_;
	size_t len_;
	size_t pos_ = 0;
	bool failed_ = false;
};

class ByteWriter {
public:
	explicit ByteWriter(std::vector<uint8_t>& out) : out_(out) {}
	void u8(uint8_t v) { out_.push_back(v); }
	void u16(uint16_t v) {
		out_.push_back(static_cast<uint8_t>(v & 0xffu));
		out_.push_back(static_cast<uint8_t>((v >> 8) & 0xffu));
	}
	void u32(uint32_t v) {
		out_.push_back(static_cast<uint8_t>(v & 0xffu));
		out_.push_back(static_cast<uint8_t>((v >> 8) & 0xffu));
		out_.push_back(static_cast<uint8_t>((v >> 16) & 0xffu));
		out_.push_back(static_cast<uint8_t>((v >> 24) & 0xffu));
	}
	void u64(uint64_t v) {
		u32(static_cast<uint32_t>(v & 0xffffffffu));
		u32(static_cast<uint32_t>((v >> 32) & 0xffffffffu));
	}
	// Writes EDOPro 10-byte loc_info: [controller:u8][location:u8][sequence:u32][position:u32]
	void edopro_loc(uint8_t con, uint8_t loc, uint32_t seq, uint32_t pos) {
		u8(con);
		u8(loc);
		u32(seq);
		u32(pos);
	}
	// Unpacks 4-byte packed srvpro location into 10-byte EDOPro loc_info
	void unpack_loc32(uint32_t packed) {
		uint8_t con = static_cast<uint8_t>(packed & 0xffu);
		uint8_t loc = static_cast<uint8_t>((packed >> 8) & 0xffu);
		uint32_t seq = (packed >> 16) & 0xffu;
		uint32_t pos = (packed >> 24) & 0xffu;
		edopro_loc(con, loc, seq, pos);
	}

private:
	std::vector<uint8_t>& out_;
};

} // namespace

std::string BuildRulePasswordString(const RuleTokenOptions& opts) {
	std::string res;
	if(!opts.mode_prefix.empty()) {
		res.append(opts.mode_prefix);
		if(!opts.custom_rules) {
			res.push_back('#');
		}
	}
	if(opts.custom_rules) {
		std::vector<std::string> tokens;
		if(opts.start_lp != 8000)
			tokens.push_back("LP" + std::to_string(opts.start_lp));
		if(opts.time_limit != 180)
			tokens.push_back("TM" + std::to_string(opts.time_limit));
		if(opts.master_rule != 5)
			tokens.push_back("MR" + std::to_string(opts.master_rule));
		if(!tokens.empty()) {
			if(!res.empty() && res.back() != ',')
				res.push_back(',');
			for(size_t i = 0; i < tokens.size(); ++i) {
				if(i > 0) res.push_back(',');
				res.append(tokens[i]);
			}
			res.push_back('#');
		} else if(!res.empty() && res.back() != '#') {
			res.push_back('#');
		}
	}
	if(!opts.password.empty()) {
		if(res.empty() || res.back() != '#')
			res.push_back('$');
		res.append(opts.password);
	}
	// Truncate safely to <= 19 ASCII/UTF-16 units leaving null terminator in pass[20]
	if(res.size() > 19)
		res.resize(19);
	return res;
}

void EncodePassUtf16(std::string_view utf8_pass, uint16_t out_pass[20]) {
	std::memset(out_pass, 0, sizeof(uint16_t) * 20);
	size_t out_idx = 0;
	for(size_t i = 0; i < utf8_pass.size() && out_idx < 19; ) {
		unsigned char c = static_cast<unsigned char>(utf8_pass[i]);
		uint32_t cp = 0;
		if((c & 0x80u) == 0) {
			cp = c;
			i += 1;
		} else if((c & 0xe0u) == 0xc0u && i + 1 < utf8_pass.size()) {
			cp = ((c & 0x1fu) << 6) | (static_cast<unsigned char>(utf8_pass[i + 1]) & 0x3fu);
			i += 2;
		} else if((c & 0xf0u) == 0xe0u && i + 2 < utf8_pass.size()) {
			cp = ((c & 0x0fu) << 12) | ((static_cast<unsigned char>(utf8_pass[i + 1]) & 0x3fu) << 6) | (static_cast<unsigned char>(utf8_pass[i + 2]) & 0x3fu);
			i += 3;
		} else if((c & 0xf8u) == 0xf0u && i + 3 < utf8_pass.size()) {
			cp = ((c & 0x07u) << 18) | ((static_cast<unsigned char>(utf8_pass[i + 1]) & 0x3fu) << 12) | ((static_cast<unsigned char>(utf8_pass[i + 2]) & 0x3fu) << 6) | (static_cast<unsigned char>(utf8_pass[i + 3]) & 0x3fu);
			i += 4;
		} else {
			i += 1;
			continue;
		}
		if(cp <= 0xffffu) {
			out_pass[out_idx++] = static_cast<uint16_t>(cp);
		} else if(out_idx + 1 < 19) {
			cp -= 0x10000u;
			out_pass[out_idx++] = static_cast<uint16_t>(0xd800u | (cp >> 10));
			out_pass[out_idx++] = static_cast<uint16_t>(0xdc00u | (cp & 0x3ffu));
		} else {
			break;
		}
	}
}

std::vector<uint8_t> EncodeJoinGame(uint16_t proto_ver, uint32_t gameid, std::string_view pass_utf8) {
	// Exact classic YGOPro / srvpro CTOS_JoinGame layout (48 bytes):
	// u16 version, u16 pad(0), u32 gameid, u16 pass[20] (omitting EDOPro version2)
	std::vector<uint8_t> out;
	out.reserve(48);
	ByteWriter w(out);
	w.u16(proto_ver);
	w.u16(0);
	w.u32(gameid);
	uint16_t pass16[20]{};
	EncodePassUtf16(pass_utf8, pass16);
	for(int i = 0; i < 20; ++i)
		w.u16(pass16[i]);
	return out;
}

bool DecodeJoinGame(const uint8_t* data, size_t len, HostInfo& out_info, const std::vector<uint32_t>& lflist_hashes) {
	// Classic srvpro STOC_JoinGame HostInfo is 20 bytes (or 24 with alignment pad):
	// u32 lflist, u8 rule, u8 mode, u8 duel_rule, u8 no_check_deck, u8 no_shuffle_deck, [3 pad bytes], u32 start_lp, u8 start_hand, u8 draw_count, u16 time_limit
	if(len < 20)
		return false;
	ByteReader r(data, len);
	std::memset(&out_info, 0, sizeof(HostInfo));

	uint32_t raw_lflist = r.u32();
	out_info.rule = r.u8();
	out_info.mode = r.u8();
	out_info.duel_rule = r.u8();
	out_info.no_check_deck_content = r.u8();
	out_info.no_shuffle_deck = r.u8();
	// 3 bytes struct padding before uint32_t start_lp in C/C++ classic HostInfo
	if(len >= 20 && r.remaining() >= 11) {
		r.u8(); r.u8(); r.u8();
	}
	out_info.start_lp = r.u32();
	out_info.start_hand = r.u8();
	out_info.draw_count = r.u8();
	out_info.time_limit = r.u16();
	if(!r.ok())
		return false;

	// Map 1-based lflist index (or direct hash) into local lflist hash
	if(raw_lflist > 0 && raw_lflist <= lflist_hashes.size()) {
		out_info.lflist = lflist_hashes[raw_lflist - 1];
	} else {
		out_info.lflist = raw_lflist;
	}

	// Synthesize extended EDOPro HostInfo defaults
	out_info.team1 = (out_info.mode == 2) ? 2 : 1;
	out_info.team2 = (out_info.mode == 2) ? 2 : 1;
	out_info.best_of = (out_info.mode == 1) ? 3 : 1;
	out_info.sizes = DeckSizes{ { 40, 60 }, { 0, 15 }, { 0, 15 } };
	out_info.forbiddentypes = 0;
	out_info.extra_rules = 0;

	switch(out_info.duel_rule) {
	case 1: out_info.duel_flag_low = DUEL_MODE_MR1; break;
	case 2: out_info.duel_flag_low = DUEL_MODE_MR2; break;
	case 3: out_info.duel_flag_low = DUEL_MODE_MR3; break;
	case 4: out_info.duel_flag_low = DUEL_MODE_MR4; break;
	default: out_info.duel_flag_low = DUEL_MODE_MR5; break;
	}
	return true;
}

bool EncodeUpdateDeck(const std::vector<uint32_t>& main_codes,
					  const std::vector<uint32_t>& extra_codes,
					  const std::vector<uint32_t>& side_codes,
					  const std::vector<uint32_t>& main_types,
					  std::vector<uint8_t>& out_payload,
					  std::string& out_error) {
	for(uint32_t t : main_types) {
		if((t & CARD_TYPE_SKILL) != 0) {
			out_error = "Skill cards (0x8000000) are not supported on srvpro servers. Please remove Skill cards from your deck.";
			return false;
		}
	}
	out_payload.clear();
	const uint32_t mainc = static_cast<uint32_t>(main_codes.size() + extra_codes.size());
	const uint32_t sidec = static_cast<uint32_t>(side_codes.size());
	out_payload.reserve(8 + (mainc + sidec) * 4);
	ByteWriter w(out_payload);
	w.u32(mainc);
	w.u32(sidec);
	for(uint32_t code : main_codes) w.u32(code);
	for(uint32_t code : extra_codes) w.u32(code);
	for(uint32_t code : side_codes) w.u32(code);
	return true;
}

bool TranslateInboundGameMsg(const uint8_t* in, size_t in_len, std::vector<uint8_t>& out, SessionState& state) {
	out.clear();
	if(in_len == 0)
		return false;

	ByteReader r(in, in_len);
	ByteWriter w(out);
	const uint8_t msg = r.u8();
	w.u8(msg);

	const bool is_pre_1361 = state.proto_version < PROTO_VER_1361;

	switch(msg) {
	case MSG_MOVE: {
		// srvpro: code:u32, prev_loc:u32(packed), cur_loc:u32(packed), reason:u32
		// EDOPro: code:u32, prev_loc:10B, cur_loc:10B, reason:u32
		w.u32(r.u32());
		w.unpack_loc32(r.u32());
		w.unpack_loc32(r.u32());
		w.u32(r.u32());
		return r.ok();
	}
	case MSG_POS_CHANGE: {
		// srvpro: code:u32, con:u8, loc:u8, seq:u8, prev_pos:u8, cur_pos:u8
		// EDOPro: code:u32, con:u8, loc:u8, seq:u32, prev_pos:u8, cur_pos:u8
		w.u32(r.u32());
		w.u8(r.u8());
		w.u8(r.u8());
		w.u32(r.u8());
		w.u8(r.u8());
		w.u8(r.u8());
		return r.ok();
	}
	case MSG_SET: {
		// srvpro: code:u32, loc:u32(packed)
		// EDOPro: code:u32, loc:10B
		w.u32(r.u32());
		w.unpack_loc32(r.u32());
		return r.ok();
	}
	case MSG_CONFIRM_CARDS: {
		// srvpro: player:u8, [skip_panel:u8 if >=0x1361], count:u8, [code:u32, con:u8, loc:u8, seq:u8]...
		// EDOPro: player:u8, count:u32, [code:u32, con:u8, loc:u8, seq:u32]...
		w.u8(r.u8());
		if(!is_pre_1361) {
			(void)r.u8(); // skip_panel flag introduced in 0x1361
		}
		uint8_t count = r.u8();
		w.u32(count);
		for(uint8_t i = 0; i < count; ++i) {
			w.u32(r.u32());
			w.u8(r.u8());
			w.u8(r.u8());
			w.u32(r.u8());
		}
		return r.ok();
	}
	case MSG_SELECT_CARD:
	case MSG_SELECT_TRIBUTE: {
		state.last_prompt_msg = msg;
		// srvpro: player:u8, cancelable:u8, min:u8, max:u8, count:u8, [code:u32, con:u8, loc:u8, seq:u8, pos/release_param:u8]...
		// EDOPro: player:u8, cancelable:u8, min:u32, max:u32, count:u32, [code:u32, loc_info(10B) or (con,loc,seq32,rel)]...
		w.u8(r.u8());
		w.u8(r.u8());
		w.u32(r.u8());
		w.u32(r.u8());
		uint8_t count = r.u8();
		w.u32(count);
		for(uint8_t i = 0; i < count; ++i) {
			w.u32(r.u32());
			uint8_t con = r.u8();
			uint8_t loc = r.u8();
			uint8_t seq = r.u8();
			if(msg == MSG_SELECT_CARD) {
				uint8_t pos = r.u8();
				w.edopro_loc(con, loc, seq, pos);
			} else {
				uint8_t rel = r.u8();
				w.u8(con);
				w.u8(loc);
				w.u32(seq);
				w.u8(rel);
			}
		}
		return r.ok();
	}
	case MSG_SELECT_UNSELECT_CARD: {
		state.last_prompt_msg = msg;
		// srvpro: player:u8, finishable:u8, cancelable:u8, min:u8, max:u8, select_count:u8, [code:u32, loc32]..., unselect_count:u8, [code:u32, loc32]...
		// EDOPro: player:u8, finishable:u8, cancelable:u8, min:u32, max:u32, select_count:u32, [code:u32, loc10B]..., unselect_count:u32, [code:u32, loc10B]...
		w.u8(r.u8());
		w.u8(r.u8());
		w.u8(r.u8());
		w.u32(r.u8());
		w.u32(r.u8());
		uint8_t sel_cnt = r.u8();
		w.u32(sel_cnt);
		for(uint8_t i = 0; i < sel_cnt; ++i) {
			w.u32(r.u32());
			w.unpack_loc32(r.u32());
		}
		uint8_t unsel_cnt = r.u8();
		w.u32(unsel_cnt);
		for(uint8_t i = 0; i < unsel_cnt; ++i) {
			w.u32(r.u32());
			w.unpack_loc32(r.u32());
		}
		return r.ok();
	}
	case MSG_SELECT_CHAIN: {
		state.last_prompt_msg = msg;
		// srvpro: player:u8, spe_count:u8, forced:u8, hint0:u32, hint1:u32, count:u8,
		//         each item: [edesc_type/flag:u8, code:u32, loc32, desc:u32] (pre-1361 omits flag/desc64)
		// EDOPro: player:u8, count:u32, spe_count:u8, forced:u8, hint0:u32, hint1:u32,
		//         each item: [code:u32, loc10B, desc:u64, edesc:u8]
		uint8_t player = r.u8();
		uint8_t spe_count = r.u8();
		uint8_t forced = r.u8();
		uint32_t hint0 = r.u32();
		uint32_t hint1 = r.u32();
		uint8_t count = r.u8();
		w.u8(player);
		w.u32(count);
		w.u8(spe_count);
		w.u8(forced);
		w.u32(hint0);
		w.u32(hint1);
		for(uint8_t i = 0; i < count; ++i) {
			uint8_t flag = is_pre_1361 ? 0 : r.u8();
			uint32_t code = r.u32();
			uint32_t loc32 = r.u32();
			uint32_t desc = r.u32();
			w.u32(code);
			w.unpack_loc32(loc32);
			w.u64(desc);
			w.u8(flag);
		}
		return r.ok();
	}
	case MSG_SELECT_SUM: {
		state.last_prompt_msg = msg;
		// srvpro: [mode:u8 if >=0x1361], player:u8, acc:u32, min:u8, max:u8,
		//         must_count:u8, [code:u32, con:u8, loc:u8, seq:u8, opparam:u32]...,
		//         can_count:u8, [code:u32, con:u8, loc:u8, seq:u8, opparam:u32]...
		// EDOPro: mode:u8, player:u8, acc:u32, min:u32, max:u32,
		//         must_count:u32, [code:u32, con:u8, loc:u8, seq:u32, opparam:u32]...,
		//         can_count:u32, [code:u32, con:u8, loc:u8, seq:u32, opparam:u32]...
		uint8_t mode = is_pre_1361 ? 0 : r.u8();
		state.select_sum_has_mode = !is_pre_1361;
		w.u8(mode);
		w.u8(r.u8()); // player
		w.u32(r.u32()); // acc
		w.u32(r.u8()); // min
		w.u32(r.u8()); // max
		uint8_t must_cnt = r.u8();
		state.select_sum_must_count = must_cnt;
		w.u32(must_cnt);
		for(uint8_t i = 0; i < must_cnt; ++i) {
			w.u32(r.u32());
			w.u8(r.u8());
			w.u8(r.u8());
			w.u32(r.u8());
			w.u32(r.u32());
		}
		uint8_t can_cnt = r.u8();
		w.u32(can_cnt);
		for(uint8_t i = 0; i < can_cnt; ++i) {
			w.u32(r.u32());
			w.u8(r.u8());
			w.u8(r.u8());
			w.u32(r.u8());
			w.u32(r.u32());
		}
		return r.ok();
	}
	case MSG_ANNOUNCE_RACE: {
		state.last_prompt_msg = msg;
		// srvpro: player:u8, count:u8, available:u32
		// EDOPro: player:u8, count:u8, available:u64
		w.u8(r.u8());
		w.u8(r.u8());
		w.u64(r.u32());
		return r.ok();
	}
	case MSG_EQUIP:
	case MSG_CARD_TARGET:
	case MSG_CANCEL_TARGET:
	case MSG_ATTACK: {
		// srvpro: loc1:u32, loc2:u32
		// EDOPro: loc1:10B, loc2:10B
		w.unpack_loc32(r.u32());
		w.unpack_loc32(r.u32());
		return r.ok();
	}
	case MSG_BECOME_TARGET: {
		// srvpro: count:u8, [loc32]...
		// EDOPro: count:u32, [loc10B]...
		uint8_t cnt = r.u8();
		w.u32(cnt);
		for(uint8_t i = 0; i < cnt; ++i)
			w.unpack_loc32(r.u32());
		return r.ok();
	}
	default: {
		// Track prompt messages that use pass-through 32-bit responses
		if(msg >= MSG_SELECT_BATTLECMD && msg <= MSG_ANNOUNCE_NUMBER)
			state.last_prompt_msg = msg;
		r.copy_rest(out);
		return true;
	}
	}
}

bool TranslateOutboundResponse(const uint8_t* in, size_t in_len, std::vector<uint8_t>& out, const SessionState& state) {
	out.clear();
	if(in_len == 0)
		return false;

	ByteReader r(in, in_len);
	ByteWriter w(out);

	switch(state.last_prompt_msg) {
	case MSG_SELECT_CARD:
	case MSG_SELECT_TRIBUTE: {
		if(in_len == 4) {
			uint32_t v = r.u32();
			if(v == 0xffffffffu) {
				// Cancel response (-1) stays 4-byte int32(-1)
				w.u32(v);
				return true;
			}
		}
		// EDOPro: [count:u32][idx:u32...] -> srvpro: [count:u8][idx:u8...]
		ByteReader r2(in, in_len);
		uint32_t count = r2.u32();
		if(!r2.ok() || count > 255)
			return false;
		w.u8(static_cast<uint8_t>(count));
		for(uint32_t i = 0; i < count; ++i) {
			uint32_t idx = r2.u32();
			w.u8(static_cast<uint8_t>(idx & 0xffu));
		}
		return r2.ok();
	}
	case MSG_SELECT_SUM: {
		// EDOPro sends [selected_can_count:u32][idx:u32...] (or already including must cards if marked)
		// srvpro expects [total_count:u8][0, 1, ..., must_count-1, (must_count + can_idx)...]
		uint32_t sel_count = r.u32();
		if(!r.ok() || sel_count + state.select_sum_must_count > 255)
			return false;
		const uint8_t total = static_cast<uint8_t>(state.select_sum_must_count + sel_count);
		w.u8(total);
		for(uint8_t m = 0; m < state.select_sum_must_count; ++m)
			w.u8(m);
		for(uint32_t i = 0; i < sel_count; ++i) {
			uint32_t idx = r.u32();
			w.u8(static_cast<uint8_t>((idx + state.select_sum_must_count) & 0xffu));
		}
		return r.ok();
	}
	case MSG_SELECT_UNSELECT_CARD: {
		// EDOPro: [count:u32][idx:u32] or [-1:i32] -> srvpro: [count:u8][idx:u8] or [-1:i32]
		uint32_t first = r.u32();
		if(in_len == 4 && first == 0xffffffffu) {
			w.u32(first);
			return true;
		}
		if(first == 0) {
			w.u32(0xffffffffu);
			return true;
		}
		w.u8(static_cast<uint8_t>(first & 0xffu));
		for(uint32_t i = 0; i < first; ++i)
			w.u8(static_cast<uint8_t>(r.u32() & 0xffu));
		return r.ok();
	}
	case MSG_ANNOUNCE_RACE: {
		// EDOPro: uint64_t race -> srvpro: uint32_t race
		uint64_t race64 = (in_len >= 8) ? r.u64() : static_cast<uint64_t>(r.u32());
		w.u32(static_cast<uint32_t>(race64 & 0xffffffffu));
		return r.ok();
	}
	default: {
		out.assign(in, in + in_len);
		return true;
	}
	}
}

bool ParseSrvproRoomsResponse(const std::string& body, std::vector<ParsedSrvproRoom>& out_rooms, std::string& out_error) {
	out_rooms.clear();
	out_error.clear();
	if(body.empty()) {
		out_error = "Empty room list response from srvpro server";
		return false;
	}
	// Defensive check for srvpro HTTP 200 error string ("密码错误" = wrong roomlist password)
	if(body.find("\xE5\xAF\x86\xE7\xA0\x81\xE9\x94\x99\xE8\xAF\xAF") != std::string::npos) {
		out_error = "srvpro room list authentication failed (\xE5\xAF\x86\xE7\xA0\x81\xE9\x94\x99\xE8\xAF\xAF)";
		return false;
	}

	nlohmann::json j;
	try {
		j = nlohmann::json::parse(body);
	} catch(const std::exception& e) {
		out_error = std::string("Invalid JSON from srvpro /api/getrooms: ") + e.what();
		return false;
	}

	const nlohmann::json* rooms_arr = nullptr;
	if(j.is_object() && j.contains("rooms") && j["rooms"].is_array()) {
		rooms_arr = &j["rooms"];
	} else if(j.is_array()) {
		rooms_arr = &j;
	} else {
		out_error = "srvpro /api/getrooms response missing 'rooms' array";
		return false;
	}

	auto parse_bool_loose = [](const nlohmann::json& obj, const char* key, bool def = false) -> bool {
		auto it = obj.find(key);
		if(it == obj.end() || it->is_null()) return def;
		if(it->is_boolean()) return it->get<bool>();
		if(it->is_number_integer()) return it->get<int>() != 0;
		if(it->is_string()) {
			const auto& s = it->get_ref<const std::string&>();
			return s == "true" || s == "1" || s == "yes";
		}
		return def;
	};

	auto parse_int_loose = [](const nlohmann::json& obj, const char* key, int def) -> int {
		auto it = obj.find(key);
		if(it == obj.end() || it->is_null()) return def;
		if(it->is_number_integer()) return it->get<int>();
		if(it->is_string()) {
			try { return std::stoi(it->get_ref<const std::string&>()); } catch(...) {}
		}
		return def;
	};

	for(const auto& obj : *rooms_arr) {
		if(!obj.is_object()) continue;
		ParsedSrvproRoom room;
		if(auto it = obj.find("roomid"); it != obj.end()) {
			if(it->is_string()) {
				room.roomid_str = it->get<std::string>();
				try { room.roomid_num = static_cast<uint32_t>(std::stoul(room.roomid_str)); } catch(...) { room.roomid_num = 0; }
			} else if(it->is_number_integer()) {
				room.roomid_num = static_cast<uint32_t>(it->get<int64_t>());
				room.roomid_str = std::to_string(room.roomid_num);
			}
		}
		if(auto it = obj.find("roomname"); it != obj.end() && it->is_string())
			room.roomname = it->get<std::string>();
		if(auto it = obj.find("roomnotes"); it != obj.end() && it->is_string())
			room.roomnotes = it->get<std::string>();
		room.needpass = parse_bool_loose(obj, "needpass", false);
		if(auto it = obj.find("istart"); it != obj.end() && it->is_string())
			room.started = (it->get_ref<const std::string&>() == "start");
		else
			room.started = parse_bool_loose(obj, "started", false);
		room.mode = parse_int_loose(obj, "roommode", 0);
		room.rule = parse_int_loose(obj, "rule", 0);
		room.duel_rule = parse_int_loose(obj, "duel_rule", 5);
		room.start_lp = parse_int_loose(obj, "start_lp", 8000);
		room.start_hand = parse_int_loose(obj, "start_hand", 5);
		room.draw_count = parse_int_loose(obj, "draw_count", 1);
		room.time_limit = parse_int_loose(obj, "time_limit", 180);
		if(auto it = obj.find("users"); it != obj.end() && it->is_array()) {
			for(const auto& u : *it) {
				if(u.is_object() && u.contains("name") && u["name"].is_string())
					room.players.push_back(u["name"].get<std::string>());
				else if(u.is_string())
					room.players.push_back(u.get<std::string>());
			}
		}
		out_rooms.push_back(std::move(room));
	}
	return true;
}

} // namespace srvpro
} // namespace ygo
