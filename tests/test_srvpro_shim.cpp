// Automated crossplay & core utility test suite for EDOProMod
// Verifies srvpro wire compatibility vectors (ygopro-msg-encode / koishipro-core.js),
// defensive /api/getrooms parser, UAX #14 CJK Kinsoku Shori line-breaking,
// UTF-8 <-> UTF-16 surrogate pair conversion, and Romaji -> Hiragana conversion.

#include "../gframe/srvpro_shim.h"
#include "../gframe/network.h"
#include "../gframe/ocgapi_constants.h"
#include "../gframe/cjk_line_break.h"
#include "../gframe/romaji_kana.h"
#include "../gframe/bufferio.h"

#include <cassert>
#include <cstdint>
#include <cstring>
#include <iostream>
#include <string>
#include <vector>

using namespace ygo;

static uint32_t ReadU32(const std::vector<uint8_t>& v, size_t off) {
	return static_cast<uint32_t>(v[off])
		| (static_cast<uint32_t>(v[off + 1]) << 8)
		| (static_cast<uint32_t>(v[off + 2]) << 16)
		| (static_cast<uint32_t>(v[off + 3]) << 24);
}

static uint64_t ReadU64(const std::vector<uint8_t>& v, size_t off) {
	return static_cast<uint64_t>(ReadU32(v, off)) | (static_cast<uint64_t>(ReadU32(v, off + 4)) << 32);
}

static void TestJoinGameEncoding() {
	srvpro::RuleTokenOptions opts;
	opts.mode_prefix = "M";
	opts.custom_rules = true;
	opts.start_lp = 4000;
	opts.time_limit = 120;
	opts.master_rule = 5;
	opts.password = "abc";
	std::string pass = srvpro::BuildRulePasswordString(opts);
	assert(pass == "M,LP4000,TM120#abc");
	assert(pass.size() <= 19);

	auto pkt = srvpro::EncodeJoinGame(srvpro::PROTO_VER_1361, 0, pass);
	// Classic srvpro CTOS_JoinGame MUST be 48 bytes (omitting EDOPro's ClientVersion version2)
	assert(pkt.size() == 48);
	assert((pkt[0] | (pkt[1] << 8)) == 0x1361);
	assert(ReadU32(pkt, 4) == 0);
	// First UTF-16 char is 'M'
	assert((pkt[8] | (pkt[9] << 8)) == 'M');
	// Last UTF-16 slot null-terminated
	assert((pkt[46] | (pkt[47] << 8)) == 0);

	auto pkt51 = srvpro::EncodeJoinGame(srvpro::PROTO_VER_1351, 42, "AI#bot");
	assert(pkt51.size() == 48);
	assert((pkt51[0] | (pkt51[1] << 8)) == 0x1351);
	assert(ReadU32(pkt51, 4) == 42);
	std::cout << "[PASS] TestJoinGameEncoding\n";
}

static void TestStocJoinGameSynthesis() {
	// Classic 24-byte srvpro HostInfo: lflist=2 (1-based), rule=0(OCG), mode=1(Match), duel_rule=5,
	// no_check=0, no_shuffle=0, 3 pad bytes, start_lp=8000, start_hand=5, draw_count=1, time_limit=240
	std::vector<uint8_t> raw = {
		0x02, 0x00, 0x00, 0x00, // lflist index 2
		0x00,                   // rule
		0x01,                   // mode = Match
		0x05,                   // duel_rule = MR5
		0x00,                   // no_check
		0x00,                   // no_shuffle
		0x00, 0x00, 0x00,       // struct padding
		0x40, 0x1F, 0x00, 0x00, // start_lp = 8000
		0x05,                   // start_hand = 5
		0x01,                   // draw_count = 1
		0xF0, 0x00              // time_limit = 240
	};
	HostInfo info{};
	std::vector<uint32_t> hashes = { 0x11111111u, 0x22222222u, 0x33333333u };
	assert(srvpro::DecodeJoinGame(raw.data(), raw.size(), info, hashes));
	assert(info.lflist == 0x22222222u);
	assert(info.best_of == 3);
	assert(info.team1 == 1 && info.team2 == 1);
	assert(info.start_lp == 8000);
	assert(info.start_hand == 5);
	assert(info.draw_count == 1);
	assert(info.time_limit == 240);
	assert(info.duel_flag_low == DUEL_MODE_MR5);
	assert(info.sizes.main.min == 40 && info.sizes.main.max == 60);
	std::cout << "[PASS] TestStocJoinGameSynthesis\n";
}

static void TestUpdateDeckAndSkillBlock() {
	std::vector<uint8_t> out;
	std::string err;
	// Valid deck: 2 main + 1 extra + 1 side -> mainc=3, sidec=1
	assert(srvpro::EncodeUpdateDeck({ 46986414, 89631139 }, { 23995346 }, { 14558127 }, { 0x11, 0x11, 0x41, 0x21 }, out, err));
	assert(out.size() == 8 + 4 * 4);
	assert(ReadU32(out, 0) == 3);
	assert(ReadU32(out, 4) == 1);
	assert(ReadU32(out, 8) == 46986414);
	assert(ReadU32(out, 16) == 23995346);
	assert(ReadU32(out, 20) == 14558127);

	// Deck containing a Skill card (0x8000000) MUST be blocked with clear notice
	assert(!srvpro::EncodeUpdateDeck({ 300101001 }, {}, {}, { srvpro::CARD_TYPE_SKILL }, out, err));
	assert(err.find("Skill") != std::string::npos);
	std::cout << "[PASS] TestUpdateDeckAndSkillBlock\n";
}

static void TestGameMsgTranslations() {
	srvpro::SessionState st;
	st.proto_version = srvpro::PROTO_VER_1361;
	std::vector<uint8_t> out;

	// 1. MSG_MOVE: packed 32-bit locations -> 10-byte EDOPro loc_info
	std::vector<uint8_t> mv = {
		MSG_MOVE,
		0xCE, 0x13, 0xCD, 0x02, // code = 46986446
		0x00, 0x02, 0x03, 0x01, // prev: con=0, loc=HAND(2), seq=3, pos=1
		0x00, 0x04, 0x02, 0x01, // cur:  con=0, loc=MZONE(4), seq=2, pos=1
		0x00, 0x00, 0x01, 0x00  // reason
	};
	assert(srvpro::TranslateInboundGameMsg(mv.data(), mv.size(), out, st));
	assert(out.size() == 1 + 4 + 10 + 10 + 4);
	assert(out[0] == MSG_MOVE);
	assert(out[5] == 0 && out[6] == 2 && ReadU32(out, 7) == 3 && ReadU32(out, 11) == 1);
	assert(out[15] == 0 && out[16] == 4 && ReadU32(out, 17) == 2 && ReadU32(out, 21) == 1);

	// 2. MSG_CONFIRM_CARDS: 0x1361 (with skip_panel byte) vs pre-0x1361 (without skip_panel byte)
	std::vector<uint8_t> conf1361 = {
		MSG_CONFIRM_CARDS, 0x00, 0x01 /*skip_panel*/, 0x01 /*count*/,
		0x78, 0x56, 0x34, 0x12, 0x01, 0x02, 0x04
	};
	assert(srvpro::TranslateInboundGameMsg(conf1361.data(), conf1361.size(), out, st));
	assert(ReadU32(out, 2) == 1);
	assert(ReadU32(out, 6) == 0x12345678u);
	assert(ReadU32(out, 12) == 4);

	st.proto_version = srvpro::PROTO_VER_1351;
	std::vector<uint8_t> conf1351 = {
		MSG_CONFIRM_CARDS, 0x00, 0x01 /*count*/,
		0x78, 0x56, 0x34, 0x12, 0x01, 0x02, 0x04
	};
	assert(srvpro::TranslateInboundGameMsg(conf1351.data(), conf1351.size(), out, st));
	assert(ReadU32(out, 2) == 1);
	assert(ReadU32(out, 6) == 0x12345678u);

	// 3. MSG_SELECT_CHAIN (0x1361 vs pre-0x1361 shift)
	st.proto_version = srvpro::PROTO_VER_1361;
	std::vector<uint8_t> ch1361 = {
		MSG_SELECT_CHAIN, 0x00, 0x01, 0x00,
		0x11, 0x00, 0x00, 0x00,
		0x22, 0x00, 0x00, 0x00,
		0x01, // count
		0x02, // edesc flag
		0xAA, 0x00, 0x00, 0x00, // code
		0x00, 0x02, 0x01, 0x05, // loc32
		0x99, 0x00, 0x00, 0x00  // desc32
	};
	assert(srvpro::TranslateInboundGameMsg(ch1361.data(), ch1361.size(), out, st));
	assert(ReadU32(out, 2) == 1);
	assert(ReadU32(out, 16) == 0xAAu);
	assert(ReadU64(out, 30) == 0x99u);
	assert(out[38] == 0x02);

	// 4. MSG_SELECT_SUM (with 1 forced card + 2 selectable cards) + Outbound Response prepending forced card!
	std::vector<uint8_t> sum1361 = {
		MSG_SELECT_SUM, 0x00 /*mode*/, 0x00 /*player*/,
		0x08, 0x00, 0x00, 0x00, // acc = 8
		0x01, 0x02,             // min=1, max=2
		0x01,                   // must_count = 1
		0x01, 0x00, 0x00, 0x00, 0x00, 0x04, 0x00, 0x04, 0x00, 0x00, 0x00, // forced card
		0x02,                   // can_count = 2
		0x02, 0x00, 0x00, 0x00, 0x00, 0x04, 0x01, 0x04, 0x00, 0x00, 0x00,
		0x03, 0x00, 0x00, 0x00, 0x00, 0x04, 0x02, 0x04, 0x00, 0x00, 0x00
	};
	assert(srvpro::TranslateInboundGameMsg(sum1361.data(), sum1361.size(), out, st));
	assert(st.last_prompt_msg == MSG_SELECT_SUM);
	assert(st.select_sum_must_count == 1);

	// Outbound CTOS_RESPONSE for SELECT_SUM: EDOPro picked selectable index 1 -> srvpro must receive [count=2][0 (forced), 2 (1+1)]
	std::vector<uint8_t> resp_in = { 0x01, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00 };
	std::vector<uint8_t> resp_out;
	assert(srvpro::TranslateOutboundResponse(resp_in.data(), resp_in.size(), resp_out, st));
	assert(resp_out.size() == 3);
	assert(resp_out[0] == 2 && resp_out[1] == 0 && resp_out[2] == 2);

	// 5. MSG_SELECT_CARD response conversion: EDOPro [count:u32][idx:u32...] -> srvpro [count:u8][idx:u8...]
	st.last_prompt_msg = MSG_SELECT_CARD;
	std::vector<uint8_t> sel_in = { 2,0,0,0, 1,0,0,0, 4,0,0,0 };
	assert(srvpro::TranslateOutboundResponse(sel_in.data(), sel_in.size(), resp_out, st));
	assert(resp_out.size() == 3 && resp_out[0] == 2 && resp_out[1] == 1 && resp_out[2] == 4);

	// 6. MSG_SELECT_UNSELECT_CARD response narrowing
	st.last_prompt_msg = MSG_SELECT_UNSELECT_CARD;
	std::vector<uint8_t> unsel_in = { 1,0,0,0, 3,0,0,0 };
	assert(srvpro::TranslateOutboundResponse(unsel_in.data(), unsel_in.size(), resp_out, st));
	assert(resp_out.size() == 2 && resp_out[0] == 1 && resp_out[1] == 3);

	// 7. MSG_ANNOUNCE_RACE narrowing 64-bit -> 32-bit
	st.last_prompt_msg = MSG_ANNOUNCE_RACE;
	std::vector<uint8_t> race_in = { 0x00, 0x20, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00 };
	assert(srvpro::TranslateOutboundResponse(race_in.data(), race_in.size(), resp_out, st));
	assert(resp_out.size() == 4 && ReadU32(resp_out, 0) == 0x2000u);

	std::cout << "[PASS] TestGameMsgTranslations\n";
}

static void TestDefensiveSrvproRoomParser() {
	std::vector<srvpro::ParsedSrvproRoom> rooms;
	std::string err;

	// HTTP 200 "密码错误" detection
	assert(!srvpro::ParseSrvproRoomsResponse("\xE5\xAF\x86\xE7\xA0\x81\xE9\x94\x99\xE8\xAF\xAF", rooms, err));
	assert(!err.empty());

	// Mixed string/int roomid and string "true"/"false" vs bool needpass
	std::string json = R"({
		"rooms": [
			{"roomid":"M#42","roomname":"OCG Match","needpass":"true","istart":"wait","users":[{"name":"Alice"}]},
			{"roomid":105,"roomname":"Casual","needpass":false,"istart":"start","users":[{"name":"Bob"},{"name":"Eve"}]}
		]
	})";
	assert(srvpro::ParseSrvproRoomsResponse(json, rooms, err));
	assert(rooms.size() == 2);
	assert(rooms[0].roomid_str == "M#42" && rooms[0].needpass == true && rooms[0].started == false);
	assert(rooms[1].roomid_num == 105 && rooms[1].needpass == false && rooms[1].started == true && rooms[1].players.size() == 2);
	std::cout << "[PASS] TestDefensiveSrvproRoomParser\n";
}

static void TestPhase2Utilities() {
	// UAX #14 Kinsoku Shori
	assert(cjk::CanBreakBetween(U'魔', U'法'));
	assert(!cjk::CanBreakBetween(U'魔', U'。')); // forbid line-start 。
	assert(!cjk::CanBreakBetween(U'「', U'魔')); // forbid line-end 「
	assert(!cjk::CanBreakBetween(U'法', U'」')); // forbid line-start 」

	// UTF-8 <-> UTF-16 surrogate pair round-trip for U+20BB7 (𠮷, 4-byte UTF-8 F0 A0 AE B7)
	std::string utf8_surr = "\xF0\xA0\xAE\xB7\xE3\x81\x82"; // 𠮷あ
	std::wstring decoded = BufferIO::DecodeUTF8(utf8_surr);
	assert(BufferIO::EncodeUTF8(decoded) == utf8_surr);

	// Romaji -> Hiragana conversion
	assert(romaji::ToHiragana(L"haru urara") == L"\u306f\u308b\u3046\u3089\u3089");
	assert(romaji::NormalizeKana(L"\u30d6\u30e9\u30c3\u30af") == L"\u3076\u3089\u3063\u304f");
	std::cout << "[PASS] TestPhase2Utilities\n";
}

int main() {
	TestJoinGameEncoding();
	TestStocJoinGameSynthesis();
	TestUpdateDeckAndSkillBlock();
	TestGameMsgTranslations();
	TestDefensiveSrvproRoomParser();
	TestPhase2Utilities();
	std::cout << "ALL EDOProMod CROSSPLAY & UTILITY TESTS PASSED!\n";
	return 0;
}
