package data

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func createTestCDB(t *testing.T, path string, rows []struct {
	id   uint32
	typ  uint32
	atk  int32
	def  int32
	name string
	desc string
}) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open sqlite %s: %v", path, err)
	}
	defer db.Close()

	_, err = db.Exec(`
		CREATE TABLE datas (
			id INTEGER PRIMARY KEY,
			ot INTEGER, alias INTEGER, setcode INTEGER, type INTEGER,
			atk INTEGER, def INTEGER, level INTEGER, race INTEGER,
			attribute INTEGER, category INTEGER
		);
		CREATE TABLE texts (
			id INTEGER PRIMARY KEY,
			name TEXT, desc TEXT
		);
	`)
	if err != nil {
		t.Fatalf("create tables: %v", err)
	}
	for _, r := range rows {
		_, err = db.Exec(`INSERT INTO datas VALUES (?, 3, 0, 0, ?, ?, ?, 3, 16, 4, 0)`, r.id, r.typ, r.atk, r.def)
		if err != nil {
			t.Fatalf("insert datas: %v", err)
		}
		_, err = db.Exec(`INSERT INTO texts VALUES (?, ?, ?)`, r.id, r.name, r.desc)
		if err != nil {
			t.Fatalf("insert texts: %v", err)
		}
	}
}

func TestJapaneseModeSearchWithEnglishText(t *testing.T) {
	tmp := t.TempDir()

	enRows := []struct {
		id   uint32
		typ  uint32
		atk  int32
		def  int32
		name string
		desc string
	}{
		{
			id:   14558127,
			typ:  TypeMonster | TypeEffect | TypeTuner,
			atk:  0,
			def:  1800,
			name: "Ash Blossom & Joyous Spring",
			desc: "When a card or effect is activated that includes any of these effects (Quick Effect): You can discard this card; negate that effect.",
		},
		{
			id:   89631139,
			typ:  TypeMonster | TypeNormal,
			atk:  3000,
			def:  2500,
			name: "Blue-Eyes White Dragon",
			desc: "This legendary dragon is a powerful engine of destruction.",
		},
	}

	jaRows := []struct {
		id   uint32
		typ  uint32
		atk  int32
		def  int32
		name string
		desc string
	}{
		{
			id:   14558127,
			typ:  TypeMonster | TypeEffect | TypeTuner,
			atk:  0,
			def:  1800,
			name: "灰流うらら",
			desc: "このカード名の効果は１ターンに１度しか使用できない。①：以下のいずれかの効果を含む魔法・罠・モンスターの効果が発動した時、このカードを手札から捨てて発動できる。その効果を無効にする。",
		},
		{
			id:   89631139,
			typ:  TypeMonster | TypeNormal,
			atk:  3000,
			def:  2500,
			name: "青眼の白龍",
			desc: "高い攻撃力を誇る伝説のドラゴン。どんな相手でも粉砕する、その破壊力は計り知れない。",
		},
	}

	createTestCDB(t, filepath.Join(tmp, "profiles", "ygopro", "cards.cdb"), enRows)
	createTestCDB(t, filepath.Join(tmp, "config", "languages", "ja", "cards.cdb"), jaRows)

	db, err := LoadCardDBWithLang(tmp, "Japanese (ja)")
	if err != nil {
		t.Fatalf("LoadCardDBWithLang(ja): %v", err)
	}

	ash := db.Cards[14558127]
	if ash == nil {
		t.Fatalf("Ash Blossom missing from DB")
	}
	if ash.Name != "灰流うらら" {
		t.Fatalf("expected Japanese display name, got %q", ash.Name)
	}
	if ash.NameEN != "Ash Blossom & Joyous Spring" {
		t.Fatalf("expected preserved English name, got %q", ash.NameEN)
	}

	newFilter := func(q string) SearchFilter {
		return SearchFilter{
			Query:     q,
			Category:  "All",
			Attribute: "All",
			Race:      "All",
			Level:     -1,
			Scale:     -1,
			ATKMin:    -1,
			ATKMax:    -1,
			DEFMin:    -1,
			DEFMax:    -1,
			LimitOnly: -1,
		}
	}

	// 1. Search by English card name while in Japanese mode
	res := db.Filter(newFilter("Ash Blossom"), 50)
	if len(res) != 1 || res[0].ID != 14558127 {
		t.Fatalf("expected Ash Blossom by EN name in JP mode, got %d results", len(res))
	}

	// 2. Search by English card text/effect while in Japanese mode
	res = db.Filter(newFilter("negate that effect"), 50)
	if len(res) != 1 || res[0].ID != 14558127 {
		t.Fatalf("expected Ash Blossom by EN effect text in JP mode, got %d results", len(res))
	}

	res = db.Filter(newFilter("engine of destruction"), 50)
	if len(res) != 1 || res[0].ID != 89631139 {
		t.Fatalf("expected Blue-Eyes by EN flavor text in JP mode, got %d results", len(res))
	}

	// 3. Search by Japanese name and Japanese effect text still works
	res = db.Filter(newFilter("うらら"), 50)
	if len(res) != 1 || res[0].ID != 14558127 {
		t.Fatalf("expected Ash Blossom by JP name, got %d results", len(res))
	}
	res = db.Filter(newFilter("手札から捨てて"), 50)
	if len(res) != 1 || res[0].ID != 14558127 {
		t.Fatalf("expected Ash Blossom by JP effect text, got %d results", len(res))
	}
}

func TestChineseModeAndListLanguages(t *testing.T) {
	tmp := t.TempDir()

	enRows := []struct {
		id   uint32
		typ  uint32
		atk  int32
		def  int32
		name string
		desc string
	}{
		{
			id:   14558127,
			typ:  TypeMonster | TypeEffect | TypeTuner,
			atk:  0,
			def:  1800,
			name: "Ash Blossom & Joyous Spring",
			desc: "When a card or effect is activated that includes any of these effects (Quick Effect): You can discard this card; negate that effect.",
		},
		{
			id:   89631139,
			typ:  TypeMonster | TypeNormal,
			atk:  3000,
			def:  2500,
			name: "Blue-Eyes White Dragon",
			desc: "This legendary dragon is a powerful engine of destruction.",
		},
	}

	zhRows := []struct {
		id   uint32
		typ  uint32
		atk  int32
		def  int32
		name string
		desc string
	}{
		{
			id:   14558127,
			typ:  TypeMonster | TypeEffect | TypeTuner,
			atk:  0,
			def:  1800,
			name: "灰流丽",
			desc: "这个卡名的效果1回合只能使用1次。①：包含以下其中任意种效果的魔法·陷阱·怪兽的效果发动时，把这张卡从手卡丢弃才能发动。那个效果无效。",
		},
		{
			id:   89631139,
			typ:  TypeMonster | TypeNormal,
			atk:  3000,
			def:  2500,
			name: "青眼白龙",
			desc: "以高攻击力著称的传说之龙。任何对手都能粉碎，其破坏力不可估量。",
		},
	}

	createTestCDB(t, filepath.Join(tmp, "profiles", "ygopro", "cards.cdb"), enRows)
	createTestCDB(t, filepath.Join(tmp, "config", "languages", "zh-CN", "cards.cdb"), zhRows)

	langs := ListLanguages(tmp)
	foundZH := false
	for _, l := range langs {
		if l == "Chinese (zh-CN)" {
			foundZH = true
		}
	}
	if !foundZH {
		t.Fatalf("expected Chinese (zh-CN) in ListLanguages, got %v", langs)
	}

	db, err := LoadCardDBWithLang(tmp, "Chinese (zh-CN)")
	if err != nil {
		t.Fatalf("LoadCardDBWithLang(zh-CN): %v", err)
	}

	ash := db.Cards[14558127]
	if ash == nil {
		t.Fatalf("Ash Blossom missing from DB")
	}
	if ash.Name != "灰流丽" || ash.NameZH != "灰流丽" {
		t.Fatalf("expected Chinese display name 灰流丽, got Name=%q NameZH=%q", ash.Name, ash.NameZH)
	}
	if ash.NameEN != "Ash Blossom & Joyous Spring" {
		t.Fatalf("expected preserved English name, got %q", ash.NameEN)
	}
	if ash.DisplayName("Chinese (zh-CN)") != "灰流丽" {
		t.Fatalf("DisplayName(zh-CN) = %q, want 灰流丽", ash.DisplayName("Chinese (zh-CN)"))
	}
	if ash.DisplayDesc("Chinese (zh-CN)") != zhRows[0].desc {
		t.Fatalf("DisplayDesc(zh-CN) mismatch: %q", ash.DisplayDesc("Chinese (zh-CN)"))
	}

	newFilter := func(q string) SearchFilter {
		return SearchFilter{
			Query:     q,
			Category:  "All",
			Attribute: "All",
			Race:      "All",
			Level:     -1,
			Scale:     -1,
			ATKMin:    -1,
			ATKMax:    -1,
			DEFMin:    -1,
			DEFMax:    -1,
			LimitOnly: -1,
		}
	}

	// Search by English name & effect text while in Chinese mode
	res := db.Filter(newFilter("Ash Blossom"), 50)
	if len(res) != 1 || res[0].ID != 14558127 {
		t.Fatalf("expected Ash Blossom by EN name in CN mode, got %d results", len(res))
	}
	res = db.Filter(newFilter("engine of destruction"), 50)
	if len(res) != 1 || res[0].ID != 89631139 {
		t.Fatalf("expected Blue-Eyes by EN text in CN mode, got %d results", len(res))
	}

	// Search by Chinese name & effect text
	res = db.Filter(newFilter("灰流丽"), 50)
	if len(res) != 1 || res[0].ID != 14558127 {
		t.Fatalf("expected Ash Blossom by CN name, got %d results", len(res))
	}
	res = db.Filter(newFilter("从手卡丢弃"), 50)
	if len(res) != 1 || res[0].ID != 14558127 {
		t.Fatalf("expected Ash Blossom by CN effect text, got %d results", len(res))
	}
}
