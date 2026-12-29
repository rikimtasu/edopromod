package data

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Chinese naming standard identifiers for Tri-Standard Chinese Card Search.
const (
	CNStandardAll      = "all"      // Match across NW + Official CN + MD simultaneously
	CNStandardNW       = "nw"       // NW / 百鸽 / MyCard community translation
	CNStandardOfficial = "official" // Konami Official Simplified Chinese (简中官方)
	CNStandardMD       = "md"       // Master Duel Traditional/Simplified Chinese (MD)
)

// NormalizeCNStandard canonicalizes a Chinese search standard selector.
func NormalizeCNStandard(std string) string {
	switch strings.ToLower(strings.TrimSpace(std)) {
	case "nw", "mycard", "ygocdb", "百鸽":
		return CNStandardNW
	case "official", "cn", "ocg-sc", "简中", "简中官方":
		return CNStandardOfficial
	case "md", "masterduel", "繁中", "zh-tw":
		return CNStandardMD
	default:
		return CNStandardAll
	}
}

// TriStandardCNNames holds the three Chinese card naming standards plus popular community aliases.
type TriStandardCNNames struct {
	NW       string   `json:"nw"`
	Official string   `json:"official"`
	MD       string   `json:"md"`
	Aliases  []string `json:"aliases,omitempty"`
}

// tradToSimpReplacer normalizes common Traditional Chinese Yu-Gi-Oh! characters to Simplified Chinese
// so queries in either script match seamlessly across NW, Official CN, and MD names.
var tradToSimpReplacer = strings.NewReplacer(
	"麗", "丽", "無", "无", "態", "态", "魯", "鲁", "殺", "杀",
	"鳥", "鸟", "鮮", "鲜", "薩", "萨", "訪", "访", "問", "问",
	"碼", "码", "語", "语", "偽", "伪", "裝", "装", "萊", "莱",
	"災", "灾", "豐", "丰", "亞", "亚", "貝", "贝", "爾", "尔",
	"寶", "宝", "獵", "猎", "惡", "恶", "靈", "灵", "聖", "圣",
	"戰", "战", "號", "号", "擊", "击", "鷹", "鹰", "掃", "扫",
	"強", "强", "滿", "满", "壺", "壶", "龍", "龙", "導", "导",
	"紅", "红", "電", "电", "機", "机", "獸", "兽", "師", "师",
	"喚", "唤", "結", "结", "雙", "双", "劍", "剑", "滅", "灭",
	"絕", "绝", "閃", "闪", "淚", "泪", "剎", "刹", "肅", "肃",
	"聲", "声", "盃", "杯", "銀", "银", "斬", "斩", "絲", "丝",
	"熱", "热", "渦", "涡", "驅", "驱", "動", "动", "異", "异",
	"關", "关", "鍵", "键", "點", "点", "選", "选", "擇", "择",
	"發", "发", "壞", "坏", "場", "场", "轉", "转", "續", "续",
	"備", "备", "儀", "仪", "調", "调", "擺", "摆", "連", "连",
	"鐘", "钟", "萬", "万", "億", "亿", "與", "与", "從", "从",
	"來", "来", "時", "时", "間", "间", "開", "开", "門", "门",
	"書", "书", "畫", "画", "圖", "图", "夢", "梦", "幻", "幻",
	"影", "影", "輝", "辉", "耀", "耀", "護", "护", "衛", "卫",
	"騎士", "骑士", "騎", "骑", "鐵", "铁", "鋼", "钢", "鎖", "锁",
	"鏈", "链", "鏡", "镜", "獄", "狱", "煉", "炼", "熾", "炽",
	"燼", "烬", "蝕", "蚀", "淵", "渊", "渦", "涡", "濤", "涛",
	"霧", "雾", "嵐", "岚", "響", "响", "鳴", "鸣", "鳳", "凤",
	"凰", "凰", "翼", "翼", "羽", "羽", "鱗", "鳞", "爪", "爪",
	"牙", "牙", "魂", "魂", "魄", "魄", "體", "体", "軀", "躯",
	"華", "华", "櫻", "樱", "蓮", "莲", "薔", "蔷", "薇", "薇",
	"蟲", "虫", "蝶", "蝶", "蜘蛛", "蜘蛛", "蠍", "蝎", "蛇", "蛇",
	"龜", "龟", "鯨", "鲸", "鯊", "鲨", "獅", "狮", "虎", "虎",
	"狼", "狼", "狐", "狐", "貓", "猫", "犬", "犬", "馬", "马",
	"・", " ", "·", " ", "－", "-", "：", ":", "　", " ",
)

// FoldChineseQuery normalizes Traditional/Simplified Chinese and punctuation for tolerant search matching.
func FoldChineseQuery(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	hasNonASCII := false
	hasUpper := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x80 {
			hasNonASCII = true
			break
		}
		if c >= 'A' && c <= 'Z' {
			hasUpper = true
		}
	}
	if !hasNonASCII {
		if !hasUpper {
			return s
		}
		return strings.ToLower(s)
	}
	return tradToSimpReplacer.Replace(strings.ToLower(s))
}

// BuiltinTriStandardCN maps major competitive staples, handtraps, extra-deck bosses, and iconic cards
// across NW (百鸽/MyCard), Official CN (简中官方), and Master Duel (MD) naming standards.
var BuiltinTriStandardCN = map[uint32]TriStandardCNNames{
	// Handtraps & Staples
	14558127: {NW: "灰流丽", Official: "灰流丽", MD: "灰流麗", Aliases: []string{"灰", "小灰"}},
	23434538: {NW: "增殖的G", Official: "增殖的G", MD: "增殖的G", Aliases: []string{"蟑螂", "G"}},
	10045474: {NW: "无限泡影", Official: "无限泡影", MD: "無限泡影", Aliases: []string{"泡影", "泡"}},
	97268402: {NW: "效果遮蒙者", Official: "效果遮蔽士", MD: "效果分隔士", Aliases: []string{"效遮", "丝袜"}},
	27204311: {NW: "原始生命态 尼比鲁", Official: "原始生命态 尼比鲁", MD: "原始生命態 尼比魯", Aliases: []string{"陨石", "尼比鲁"}},
	94145021: {NW: "小丑与锁鸟", Official: "小丑与锁鸟", MD: "小丑與鎖鳥", Aliases: []string{"锁鸟"}},
	59438930: {NW: "幽鬼兔", Official: "幽鬼兔", MD: "幽鬼兔", Aliases: []string{"兔"}},
	42141493: {NW: "多维宇宙水母 弗瓦罗斯", Official: "马尔查米·弗瓦罗斯", MD: "瑪爾查米・弗瓦羅斯", Aliases: []string{"水母", "雀", "弗瓦罗斯", "欢聚友伴"}},
	84192580: {NW: "马尔查米·普露莉娅", Official: "马尔查米·普露莉娅", MD: "瑪爾查米・普露莉婭", Aliases: []string{"水母", "普露莉娅"}},
	91800273: {NW: "次元吸引者", Official: "次元吸引者", MD: "次元吸引者", Aliases: []string{"大宇宙人", "次元"}},
	24224830: {NW: "墓穴的指名者", Official: "墓穴的指名者", MD: "墓穴的指名者", Aliases: []string{"墓指", "指"}},
	65681983: {NW: "抹杀之指名者", Official: "抹杀之指名者", MD: "抹殺之指名者", Aliases: []string{"剑指", "抹指"}},
	25311006: {NW: "三战之才", Official: "三战之才", MD: "三戰之才", Aliases: []string{"三战"}},
	54366836: {NW: "三战之号", Official: "三战之号", MD: "三戰之號", Aliases: []string{"号"}},
	24299458: {NW: "禁忌的一滴", Official: "禁忌的一滴", MD: "禁忌的一滴", Aliases: []string{"一滴"}},
	54693926: {NW: "冥王结界波", Official: "冥王结界波", MD: "冥王結界波", Aliases: []string{"结界波", "冥王"}},
	14532163: {NW: "闪电风暴", Official: "闪电风暴", MD: "閃電風暴", Aliases: []string{"电暴"}},
	18144506: {NW: "鹰身女妖的羽毛扫", Official: "鹰身女妖的羽毛扫", MD: "鷹身女妖的羽毛掃", Aliases: []string{"羽毛扫"}},
	12580477: {NW: "雷击", Official: "雷击", MD: "雷擊"},
	48130397: {NW: "超融合", Official: "超融合", MD: "超融合"},
	84211599: {NW: "金满而谦虚之壶", Official: "金满而谦虚之壶", MD: "金滿而謙虛之壺", Aliases: []string{"金谦壶", "金谦"}},
	35261759: {NW: "强欲而贪欲之壶", Official: "强欲而贪欲之壶", MD: "強欲而貪欲之壺", Aliases: []string{"强贪壶", "强贪"}},
	84211598: {NW: "强欲而金满之壶", Official: "强欲而金满之壶", MD: "強欲而金滿之壺", Aliases: []string{"强金壶", "强金"}},
	41420027: {NW: "神之宣告", Official: "神之宣告", MD: "神之宣告", Aliases: []string{"神宣"}},
	40605147: {NW: "神之通告", Official: "神之通告", MD: "神之通告", Aliases: []string{"神通"}},
	82732705: {NW: "技能抽取", Official: "技能抽取", MD: "技能抽取", Aliases: []string{"技抽"}},
	15693423: {NW: "拮抗胜负", Official: "拮抗胜负", MD: "拮抗勝負", Aliases: []string{"拮抗"}},
	38814750: {NW: "PSY骨架装备·γ", Official: "PSY骨架装备·γ", MD: "PSY骨架裝備・γ", Aliases: []string{"伽马", "psy"}},
	73642296: {NW: "屋敷童", Official: "屋敷童", MD: "屋敷童", Aliases: []string{"屋敷", "鬼屋"}},
	52038441: {NW: "朔夜时雨", Official: "朔夜时雨", MD: "朔夜時雨", Aliases: []string{"时雨"}},
	97045737: {NW: "圣王的粉碎", Official: "圣王的粉碎", MD: "聖王的粉碎", Aliases: []string{"圣王"}},
	40366667: {NW: "灵王的波动", Official: "灵王的波动", MD: "靈王的波動", Aliases: []string{"灵王"}},
	// Extra Deck Staples & Bosses
	84815190: {NW: "鲜花女男爵", Official: "鲜花女男爵", MD: "鮮花女男爵", Aliases: []string{"鲜花"}},
	4280258:  {NW: "召命之神弓-阿波罗萨", Official: "召命之神弓-阿波罗萨", MD: "召命之神弓－阿波羅薩", Aliases: []string{"神弓"}},
	86066372: {NW: "访问码语者", Official: "存取码语者", MD: "訪問碼語者", Aliases: []string{"访问", "存取"}},
	29301450: {NW: "S：P小夜", Official: "S：P小夜", MD: "S：P小夜", Aliases: []string{"小夜", "sp"}},
	65741786: {NW: "I：P莱娜", Official: "I：P伪装舞会莱娜", MD: "I：P偽裝舞會萊娜", Aliases: []string{"ip", "莱娜"}},
	93039339: {NW: "厄灾之星 提·丰", Official: "厄灾之星 提·丰", MD: "厄災之星 提・豐", Aliases: []string{"提丰"}},
	90448279: {NW: "天霆号 阿宙斯", Official: "天霆号 阿宙斯", MD: "天霆號 阿宙斯", Aliases: []string{"阿宙斯", "高达"}},
	27548199: {NW: "装弹枪管狞猛龙", Official: "枪管装填狞猛龙", MD: "槍管裝填獰猛龍", Aliases: []string{"白枪管"}},
	38342335: {NW: "梦幻崩影·独角兽", Official: "梦魇曲·独角兽", MD: "夢魘曲・獨角獸", Aliases: []string{"独角兽"}},
	2857636:  {NW: "梦幻崩影·凤凰", Official: "梦魇曲·凤凰", MD: "夢魘曲・鳳凰", Aliases: []string{"凤凰"}},
	75452921: {NW: "梦幻崩影·地狱犬", Official: "梦魇曲·刻耳柏洛斯", MD: "夢魘曲・刻耳柏洛斯", Aliases: []string{"地狱犬"}},
	60303245: {NW: "转生炎兽 独角兔", Official: "转生炎兽 独角兔", MD: "轉生炎獸 獨角兔", Aliases: []string{"独角兔"}},
	41999284: {NW: "连接栗子球", Official: "连接栗子球", MD: "連接栗子球", Aliases: []string{"栗子球"}},
	98127546: {NW: "闭锁世界的冥神", Official: "闭锁世界的冥神", MD: "閉鎖世界的冥神", Aliases: []string{"冥神"}},
	70369116: {NW: "捕食植物 青锁龙森蚺", Official: "捕食植物 青锁龙森蚺", MD: "捕食植物 青鎖龍森蚺", Aliases: []string{"森蚺", "青锁龙"}},
	50588353: {NW: "水晶机巧-继承玻纤", Official: "水晶机巧-继承玻纤", MD: "水晶機巧－繼承玻纖", Aliases: []string{"水机"}},
	// Iconic & Modern Meta Cores
	89631139: {NW: "青眼白龙", Official: "青眼白龙", MD: "青眼白龍", Aliases: []string{"白龙"}},
	46986414: {NW: "黑魔术师", Official: "黑魔导", MD: "黑魔導", Aliases: []string{"黑魔导", "黑魔术"}},
	74677422: {NW: "真红眼黑龙", Official: "真红眼黑龙", MD: "真紅眼黑龍", Aliases: []string{"真红眼"}},
	72270339: {NW: "黑魔女 迪亚贝尔斯塔尔", Official: "黑魔女 迪亚贝尔斯塔", MD: "黑魔女 迪亞貝爾斯塔爾", Aliases: []string{"黑魔女"}},
	9839945:  {NW: "罪宝狩猎的恶魔", Official: "罪宝狩猎的恶魔", MD: "罪寶狩獵的惡魔", Aliases: []string{"罪宝狩猎"}},
	10209545: {NW: "蛇眼炎磷", Official: "蛇眼炎磷", MD: "蛇眼炎磷", Aliases: []string{"炎磷", "蛇眼"}},
	60764609: {NW: "魔镌的刻魔", Official: "刻印的魔镌", MD: "魔鐫的刻魔", Aliases: []string{"刻魔"}},
	68468459: {NW: "阿不思的落胤", Official: "阿不思的落胤", MD: "阿不思的落胤", Aliases: []string{"阿不思", "烙印"}},
	44362883: {NW: "烙印融合", Official: "烙印融合", MD: "烙印融合", Aliases: []string{"烙融"}},
	26077387: {NW: "闪刀姬-零衣", Official: "闪刀姬-零衣", MD: "閃刀姬－零衣", Aliases: []string{"零衣", "闪刀"}},
	63288573: {NW: "闪刀姬-篝火", Official: "闪刀姬-篝火", MD: "閃刀姬－篝火", Aliases: []string{"火刀"}},
	92731385: {NW: "珠泪哀歌族·水仙女人鱼", Official: "珠泪哀歌族·水仙女人鱼", MD: "珠淚哀歌族・水仙女人魚", Aliases: []string{"水仙女", "珠泪"}},
	32909498: {NW: "俱舍怒威族·芬里尔狼", Official: "怒刹帝利·芬里尔狼", MD: "俱舍怒威族・芬里爾狼", Aliases: []string{"芬里尔", "狼"}},
	48626373: {NW: "俱舍怒威族·阿莱斯哈特", Official: "怒刹帝利·阿莱斯哈特", MD: "俱舍怒威族・阿萊斯哈特", Aliases: []string{"大怒刹", "俱舍"}},
	81497285: {NW: "白银之城的拉比林斯", Official: "拉比林斯的白银姬", MD: "白銀之城的拉比林斯", Aliases: []string{"白银姬", "白银城"}},
	62089826: {NW: "天杯龙 派德拉", Official: "天杯龙 派德拉", MD: "天盃龍 派德拉", Aliases: []string{"天杯", "白龙天杯"}},
	60242223: {NW: "渊兽 玛格巨龙", Official: "深渊之兽 玛格巨龙", MD: "深淵之獸 瑪格巨龍", Aliases: []string{"玛格巨龙", "渊兽"}},
	33854624: {NW: "渊兽 德鲁伊鳞虫", Official: "深渊之兽 德鲁伊鳞虫", MD: "深淵之獸 德魯伊鱗蟲", Aliases: []string{"德鲁伊", "渊兽"}},
	97268403: {NW: "增援", Official: "增援", MD: "增援"},
	32807846: {NW: "增援", Official: "增援", MD: "增援"},
	81439173: {NW: "愚蠢的埋葬", Official: "愚蠢的埋葬", MD: "愚蠢的埋葬", Aliases: []string{"愚埋"}},
	11110587: {NW: "邻家割草", Official: "邻家割草", MD: "鄰家割草", Aliases: []string{"割草"}},
}

// loadTriStandardCNNames enriches CardDB cards with NW, Official CN, and MD Chinese names
// from built-in mappings, optional config/cn_aliases.json, and optional zh-CN/zh-TW/cn_* .cdb overlays.
func (db *CardDB) loadTriStandardCNNames(root string) {
	if db == nil {
		return
	}
	// 1. Apply built-in curated tri-standard competitive dictionary
	for id, names := range BuiltinTriStandardCN {
		if c := db.Cards[id]; c != nil {
			if c.NameCNNw == "" {
				c.NameCNNw = names.NW
			}
			if c.NameCNOfficial == "" {
				c.NameCNOfficial = names.Official
			}
			if c.NameCNMD == "" {
				c.NameCNMD = names.MD
			}
			if len(names.Aliases) > 0 {
				c.CNAliases = appendUniqueAliases(c.CNAliases, names.Aliases)
			}
		}
	}

	// 1b. Merge the 290+ card CN/EN community slang dictionary (duel-atlas)
	for id, aliases := range CommunityAliases() {
		if c := db.Cards[id]; c != nil {
			c.CNAliases = appendUniqueAliases(c.CNAliases, aliases)
		}
	}

	// 2. Apply optional user-supplied config/cn_aliases.json (map[uint32]TriStandardCNNames)
	aliasPath := filepath.Join(root, "config", "cn_aliases.json")
	if raw, err := os.ReadFile(aliasPath); err == nil {
		var custom map[uint32]TriStandardCNNames
		if json.Unmarshal(raw, &custom) == nil {
			for id, names := range custom {
				if c := db.Cards[id]; c != nil {
					if names.NW != "" {
						c.NameCNNw = names.NW
					}
					if names.Official != "" {
						c.NameCNOfficial = names.Official
					}
					if names.MD != "" {
						c.NameCNMD = names.MD
					}
					if len(names.Aliases) > 0 {
						c.CNAliases = append(c.CNAliases, names.Aliases...)
					}
				}
			}
		}
	}

	// 3. Apply optional localized .cdb overlays under config/languages/{zh-CN,zh-TW,cn_nw,cn_official,cn_md}/
	// Reuse already-loaded c.NameZH from config/languages/zh-CN/cards.cdb instead of re-opening SQLite.
	zhPrimaryCDB := filepath.Clean(filepath.Join(root, "config", "languages", "zh-CN", "cards.cdb"))
	if fileExists(zhPrimaryCDB) {
		for _, c := range db.Cards {
			if c != nil && c.NameZH != "" {
				c.NameCNNw = c.NameZH
			}
		}
	}
	overlayDirs := []struct {
		dir string
		std string
	}{
		{filepath.Join(root, "config", "languages", "zh-CN"), CNStandardNW},
		{filepath.Join(root, "config", "languages", "cn_nw"), CNStandardNW},
		{filepath.Join(root, "config", "languages", "cn_official"), CNStandardOfficial},
		{filepath.Join(root, "config", "languages", "zh-TW"), CNStandardMD},
		{filepath.Join(root, "config", "languages", "cn_md"), CNStandardMD},
	}
	for _, ov := range overlayDirs {
		if matches, err := filepath.Glob(filepath.Join(ov.dir, "*.cdb")); err == nil {
			for _, m := range matches {
				if filepath.Clean(m) == zhPrimaryCDB {
					continue
				}
				_ = db.loadCNOverlayCDB(m, ov.std)
			}
		}
	}
}

func (db *CardDB) loadCNOverlayCDB(path, std string) error {
	rowsMap, err := readCDBNamesOnly(path)
	if err != nil {
		return err
	}
	for id, name := range rowsMap {
		c := db.Cards[id]
		if c == nil || name == "" {
			continue
		}
		switch std {
		case CNStandardNW:
			c.NameCNNw = name
		case CNStandardOfficial:
			c.NameCNOfficial = name
		case CNStandardMD:
			c.NameCNMD = name
		}
	}
	return nil
}

// CNDisplayName returns the card's Chinese name for the requested standard, falling back across
// NW -> Official -> MD when a particular standard is unset.
func (c *Card) CNDisplayName(std string) string {
	if c == nil {
		return ""
	}
	switch NormalizeCNStandard(std) {
	case CNStandardNW:
		if c.NameCNNw != "" {
			return c.NameCNNw
		}
	case CNStandardOfficial:
		if c.NameCNOfficial != "" {
			return c.NameCNOfficial
		}
	case CNStandardMD:
		if c.NameCNMD != "" {
			return c.NameCNMD
		}
	}
	for _, s := range []string{c.NameCNNw, c.NameCNOfficial, c.NameCNMD} {
		if s != "" {
			return s
		}
	}
	return ""
}

// matchesCNStandard reports whether `c` matches folded query `qFold` under the chosen Chinese standard.
func (c *Card) matchesCNStandard(qFold, std string) bool {
	if c == nil || qFold == "" {
		return true
	}
	switch NormalizeCNStandard(std) {
	case CNStandardNW:
		if strings.Contains(FoldChineseQuery(c.NameCNNw), qFold) {
			return true
		}
	case CNStandardOfficial:
		if strings.Contains(FoldChineseQuery(c.NameCNOfficial), qFold) {
			return true
		}
	case CNStandardMD:
		if strings.Contains(FoldChineseQuery(c.NameCNMD), qFold) {
			return true
		}
	default:
		for _, n := range []string{c.NameCNNw, c.NameCNOfficial, c.NameCNMD} {
			if n != "" && strings.Contains(FoldChineseQuery(n), qFold) {
				return true
			}
		}
	}
	for _, al := range c.CNAliases {
		if al != "" && strings.Contains(FoldChineseQuery(al), qFold) {
			return true
		}
	}
	return false
}

func hasCJK(s string) bool {
	for _, r := range s {
		if (r >= 0x4E00 && r <= 0x9FFF) || (r >= 0x3400 && r <= 0x4DBF) {
			return true
		}
	}
	return false
}
