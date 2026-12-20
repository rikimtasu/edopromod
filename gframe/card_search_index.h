#ifndef CARD_SEARCH_INDEX_H
#define CARD_SEARCH_INDEX_H

#include <cstdint>
#include <mutex>
#include <string>
#include <string_view>
#include <unordered_map>
#include <vector>

struct sqlite3;
struct sqlite3_stmt;

namespace ygo {

class CardDataM;

// High-speed in-memory SQLite FTS5 (trigram) card search index.
// Narrows 15,000+ cards to exact candidate passcodes in <1ms using prepared statements.
class CardSearchIndex {
public:
	CardSearchIndex();
	~CardSearchIndex();

	CardSearchIndex(const CardSearchIndex&) = delete;
	CardSearchIndex& operator=(const CardSearchIndex&) = delete;

	void Invalidate();
	void RebuildIfNeeded(const std::unordered_map<uint32_t, CardDataM>& cards);

	// Returns true and fills `out_codes` if FTS5 could narrow the query;
	// returns false if the query is too short/unsuitable and caller should scan directly.
	bool QueryCandidates(std::wstring_view query, bool name_only, bool text_only, std::vector<uint32_t>& out_codes) const;

	bool IsReady() const;

private:
	void CloseLocked();
	bool InitDbLocked();

	mutable std::mutex mtx_;
	sqlite3* db_ = nullptr;
	sqlite3_stmt* stmt_any_ = nullptr;
	sqlite3_stmt* stmt_name_ = nullptr;
	sqlite3_stmt* stmt_text_ = nullptr;
	bool dirty_ = true;
	bool has_trigram_ = false;
	size_t indexed_count_ = 0;
};

} // namespace ygo

#endif // CARD_SEARCH_INDEX_H
