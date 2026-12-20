#include "card_search_index.h"
#include "data_manager.h"
#include "bufferio.h"
#include "romaji_kana.h"
#include <sqlite3.h>

namespace ygo {

CardSearchIndex::CardSearchIndex() = default;

CardSearchIndex::~CardSearchIndex() {
	std::lock_guard<std::mutex> lk(mtx_);
	CloseLocked();
}

void CardSearchIndex::CloseLocked() {
	if(stmt_any_) { sqlite3_finalize(stmt_any_); stmt_any_ = nullptr; }
	if(stmt_name_) { sqlite3_finalize(stmt_name_); stmt_name_ = nullptr; }
	if(stmt_text_) { sqlite3_finalize(stmt_text_); stmt_text_ = nullptr; }
	if(db_) { sqlite3_close(db_); db_ = nullptr; }
	has_trigram_ = false;
	indexed_count_ = 0;
}

bool CardSearchIndex::InitDbLocked() {
	CloseLocked();
	if(sqlite3_open(":memory:", &db_) != SQLITE_OK) {
		CloseLocked();
		return false;
	}
	sqlite3_exec(db_, "PRAGMA synchronous=OFF; PRAGMA journal_mode=OFF; PRAGMA temp_store=MEMORY;", nullptr, nullptr, nullptr);

	if(sqlite3_exec(db_, "CREATE VIRTUAL TABLE cards_fts USING fts5(code UNINDEXED, name, text, tokenize='trigram');", nullptr, nullptr, nullptr) == SQLITE_OK) {
		has_trigram_ = true;
	} else {
		CloseLocked();
		return false;
	}

	const bool ok1 = sqlite3_prepare_v2(db_, "SELECT code FROM cards_fts WHERE cards_fts MATCH ?;", -1, &stmt_any_, nullptr) == SQLITE_OK;
	const bool ok2 = sqlite3_prepare_v2(db_, "SELECT code FROM cards_fts WHERE name MATCH ?;", -1, &stmt_name_, nullptr) == SQLITE_OK;
	const bool ok3 = sqlite3_prepare_v2(db_, "SELECT code FROM cards_fts WHERE text MATCH ?;", -1, &stmt_text_, nullptr) == SQLITE_OK;
	if(!ok1 || !ok2 || !ok3) {
		CloseLocked();
		return false;
	}
	return true;
}

void CardSearchIndex::Invalidate() {
	std::lock_guard<std::mutex> lk(mtx_);
	dirty_ = true;
}

bool CardSearchIndex::IsReady() const {
	std::lock_guard<std::mutex> lk(mtx_);
	return db_ != nullptr && has_trigram_ && !dirty_ && indexed_count_ > 0;
}

void CardSearchIndex::RebuildIfNeeded(const std::unordered_map<uint32_t, CardDataM>& cards) {
	std::lock_guard<std::mutex> lk(mtx_);
	if(!dirty_ && db_ != nullptr && indexed_count_ == cards.size())
		return;
	if(!InitDbLocked()) {
		dirty_ = false;
		return;
	}

	sqlite3_stmt* ins = nullptr;
	if(sqlite3_prepare_v2(db_, "INSERT INTO cards_fts(code, name, text) VALUES(?, ?, ?);", -1, &ins, nullptr) != SQLITE_OK) {
		CloseLocked();
		dirty_ = false;
		return;
	}

	sqlite3_exec(db_, "BEGIN IMMEDIATE;", nullptr, nullptr, nullptr);
	for(const auto& kv : cards) {
		const auto& strings = kv.second.GetStrings();
		// Store kana-normalized uppercase name & text so both Latin and Hiragana/Katakana match via trigram
		std::wstring norm_name = romaji::NormalizeKana(strings.uppercase_name);
		std::wstring norm_text = romaji::NormalizeKana(strings.uppercase_text);
		std::string name_utf8 = BufferIO::EncodeUTF8(norm_name);
		std::string text_utf8 = BufferIO::EncodeUTF8(norm_text);

		sqlite3_bind_int64(ins, 1, static_cast<sqlite3_int64>(kv.first));
		sqlite3_bind_text(ins, 2, name_utf8.c_str(), static_cast<int>(name_utf8.size()), SQLITE_TRANSIENT);
		sqlite3_bind_text(ins, 3, text_utf8.c_str(), static_cast<int>(text_utf8.size()), SQLITE_TRANSIENT);
		sqlite3_step(ins);
		sqlite3_reset(ins);
	}
	sqlite3_exec(db_, "COMMIT;", nullptr, nullptr, nullptr);
	sqlite3_finalize(ins);

	indexed_count_ = cards.size();
	dirty_ = false;
}

static std::string EscapeFts5Phrase(const std::string& utf8) {
	std::string out;
	out.reserve(utf8.size() + 2);
	out.push_back('"');
	for(char ch : utf8) {
		if(ch == '"')
			out.append("\"\"");
		else
			out.push_back(ch);
	}
	out.push_back('"');
	return out;
}

bool CardSearchIndex::QueryCandidates(std::wstring_view query, bool name_only, bool text_only, std::vector<uint32_t>& out_codes) const {
	std::lock_guard<std::mutex> lk(mtx_);
	if(!db_ || !has_trigram_ || dirty_ || indexed_count_ == 0)
		return false;

	// Trigram tokenizer requires at least 3 codepoints
	std::wstring norm = romaji::NormalizeKana(query);
	if(norm.size() < 3)
		return false;

	// Also skip trigram narrowing if romaji could expand to Hiragana that wouldn't match Latin text
	// unless we query both phrases with OR.
	std::wstring hira = romaji::ToHiragana(query);

	std::string q_utf8 = BufferIO::EncodeUTF8(norm);
	std::string match_expr = EscapeFts5Phrase(q_utf8);
	if(hira.size() >= 3) {
		match_expr.append(" OR ");
		match_expr.append(EscapeFts5Phrase(BufferIO::EncodeUTF8(hira)));
	}

	sqlite3_stmt* stmt = name_only ? stmt_name_ : (text_only ? stmt_text_ : stmt_any_);
	if(!stmt)
		return false;

	sqlite3_reset(stmt);
	sqlite3_clear_bindings(stmt);
	sqlite3_bind_text(stmt, 1, match_expr.c_str(), static_cast<int>(match_expr.size()), SQLITE_TRANSIENT);

	out_codes.clear();
	while(sqlite3_step(stmt) == SQLITE_ROW) {
		out_codes.push_back(static_cast<uint32_t>(sqlite3_column_int64(stmt, 0)));
	}
	sqlite3_reset(stmt);
	return true;
}

} // namespace ygo
