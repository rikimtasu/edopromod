package data

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// ExportYDKE encodes a deck into the standard EDOPro / YGOProDeck YDKE URI:
// ydke://<base64 LE uint32 main>!<base64 LE uint32 extra>!<base64 LE uint32 side>!
func ExportYDKE(d *Deck) string {
	if d == nil {
		return "ydke://!!!"
	}
	enc := func(ids []uint32) string {
		if len(ids) == 0 {
			return ""
		}
		buf := make([]byte, len(ids)*4)
		for i, id := range ids {
			binary.LittleEndian.PutUint32(buf[i*4:], id)
		}
		return base64.StdEncoding.EncodeToString(buf)
	}
	return fmt.Sprintf("ydke://%s!%s!%s!", enc(d.Main), enc(d.Extra), enc(d.Side))
}

// ExportYDKText serializes a deck as standard .ydk text.
func ExportYDKText(d *Deck) string {
	if d == nil {
		return "#created by edopromod\n#main\n#extra\n!side\n"
	}
	var b strings.Builder
	b.WriteString("#created by edopromod\n#main\n")
	for _, id := range d.Main {
		fmt.Fprintf(&b, "%d\n", id)
	}
	b.WriteString("#extra\n")
	for _, id := range d.Extra {
		fmt.Fprintf(&b, "%d\n", id)
	}
	b.WriteString("!side\n")
	for _, id := range d.Side {
		fmt.Fprintf(&b, "%d\n", id)
	}
	return b.String()
}

// ExportCardNames formats a deck as human-readable card counts & names (matching EDOPro Shift+Export).
func ExportCardNames(d *Deck, db *CardDB) string {
	if d == nil {
		return ""
	}
	writeSection := func(b *strings.Builder, title string, ids []uint32) bool {
		if len(ids) == 0 {
			return false
		}
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString(title + ":\n")
		counts := make(map[uint32]int)
		var order []uint32
		for _, id := range ids {
			if counts[id] == 0 {
				order = append(order, id)
			}
			counts[id]++
		}
		sort.SliceStable(order, func(i, j int) bool {
			return order[i] < order[j]
		})
		for _, id := range order {
			name := fmt.Sprintf("%d", id)
			if db != nil {
				if c := db.Cards[id]; c != nil && c.Name != "" {
					name = c.Name
				}
			}
			fmt.Fprintf(b, "%dx %s\n", counts[id], name)
		}
		return true
	}
	var b strings.Builder
	writeSection(&b, "Main Deck", d.Main)
	writeSection(&b, "Extra Deck", d.Extra)
	writeSection(&b, "Side Deck", d.Side)
	return b.String()
}

// ImportYDKE decodes a ydke://main!extra!side! string (matching gframe/deck_manager.cpp byte-for-byte).
func ImportYDKE(raw string) (*Deck, error) {
	s := strings.TrimSpace(raw)
	idx := strings.Index(strings.ToLower(s), "ydke://")
	if idx < 0 {
		return nil, fmt.Errorf("missing ydke:// prefix")
	}
	s = s[idx+len("ydke://"):]
	// Stop at whitespace if pasted inside a larger message or URL
	if ws := strings.IndexAny(s, " \t\r\n"); ws >= 0 {
		s = s[:ws]
	}

	parts := strings.Split(s, "!")
	if len(parts) < 3 {
		return nil, fmt.Errorf("invalid ydke format (expected 3 '!' delimited sections)")
	}
	decodeSection := func(part string) ([]uint32, error) {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, nil
		}
		b, err := decodeFlexBase64(part)
		if err != nil {
			return nil, err
		}
		if len(b)%4 != 0 {
			return nil, fmt.Errorf("incomplete card passcode")
		}
		n := len(b) / 4
		out := make([]uint32, 0, n)
		for i := 0; i < n; i++ {
			id := binary.LittleEndian.Uint32(b[i*4:])
			if id != 0 {
				out = append(out, id)
			}
		}
		return out, nil
	}
	mainIDs, err := decodeSection(parts[0])
	if err != nil {
		return nil, fmt.Errorf("main section decode: %w", err)
	}
	extraIDs, err := decodeSection(parts[1])
	if err != nil {
		return nil, fmt.Errorf("extra section decode: %w", err)
	}
	sideIDs, err := decodeSection(parts[2])
	if err != nil {
		return nil, fmt.Errorf("side section decode: %w", err)
	}
	return &Deck{
		Name:  "Imported Deck",
		Main:  mainIDs,
		Extra: extraIDs,
		Side:  sideIDs,
	}, nil
}

// ImportOmegaBase64 decodes YGO Omega base64 + raw DEFLATE deck codes (matching EDOPro's ImportDeckBase64Omega).
func ImportOmegaBase64(raw string, db *CardDB) (*Deck, error) {
	s := strings.TrimSpace(raw)
	if s == "" || strings.ContainsAny(s, " \t\r\n") {
		return nil, fmt.Errorf("not a single-token omega code")
	}
	compressed, err := decodeFlexBase64(s)
	if err != nil || len(compressed) < 4 {
		return nil, fmt.Errorf("base64 decode failed")
	}
	fr := flate.NewReader(bytes.NewReader(compressed))
	defer fr.Close()
	buf, err := io.ReadAll(io.LimitReader(fr, 2+(60+15+15)*4+64))
	if err != nil && len(buf) < 6 {
		return nil, fmt.Errorf("deflate failed: %w", err)
	}
	if len(buf) < 6 {
		return nil, fmt.Errorf("inflated buffer too short")
	}
	mainCount := int(buf[0])
	sideCount := int(buf[1])
	if mainCount > 75 || sideCount > 15 {
		return nil, fmt.Errorf("omega counts out of range (%d/%d)", mainCount, sideCount)
	}
	needed := 2 + (mainCount+sideCount)*4
	if len(buf) < needed {
		return nil, fmt.Errorf("omega payload truncated")
	}

	d := &Deck{Name: "Omega Import"}
	off := 2
	for i := 0; i < mainCount; i++ {
		id := binary.LittleEndian.Uint32(buf[off:])
		off += 4
		if id == 0 {
			continue
		}
		if db != nil {
			if c := db.Cards[db.localID(id)]; c != nil && c.IsExtra() {
				d.Extra = append(d.Extra, id)
				continue
			}
		}
		d.Main = append(d.Main, id)
	}
	for i := 0; i < sideCount; i++ {
		id := binary.LittleEndian.Uint32(buf[off:])
		off += 4
		if id != 0 {
			d.Side = append(d.Side, id)
		}
	}
	if len(d.Main) == 0 && len(d.Extra) == 0 && len(d.Side) == 0 {
		return nil, fmt.Errorf("omega deck is empty")
	}
	return d, nil
}

var (
	cardLineRe         = regexp.MustCompile(`^(?:(\d{1,2})\s*[xX×*ｘＸ＊]?\s+)?(.+?)(?:\s*(?:[xX×*ｘＸ＊]\s*(\d{1,2})|[（(](\d{1,2})[）)]))?$`)
	inlinePasscodesRe  = regexp.MustCompile(`^\d{4,9}(?:[\s,，;；、]+\d{4,9})+$`)
	sectionCountTailRe = regexp.MustCompile(`(?:[（(]|·)?\d+(?:张|枚|cards?)?[)）]?$`)
)

// ExportYGOMobileBitPacked encodes a deck into the compact YGOMobile v1 bit-packed URL
// format (compatible with YGOMobile / deck.ourygo.top / duel-atlas YGO-DA v1).
func ExportYGOMobileBitPacked(d *Deck) (string, error) {
	if d == nil {
		return "", fmt.Errorf("deck is nil")
	}
	zones := [3][]uint32{d.Main, d.Extra, d.Side}
	if len(d.Main)+len(d.Extra)+len(d.Side) == 0 {
		return "", fmt.Errorf("deck is empty")
	}
	var headBits strings.Builder
	var dataBits strings.Builder
	writeBits := func(sb *strings.Builder, val uint64, width int) {
		for i := width - 1; i >= 0; i-- {
			if (val>>uint(i))&1 == 1 {
				sb.WriteByte('1')
			} else {
				sb.WriteByte('0')
			}
		}
	}
	for zi, ids := range zones {
		var order []uint32
		counts := map[uint32]int{}
		for _, id := range ids {
			if id == 0 {
				continue
			}
			if counts[id] == 0 {
				order = append(order, id)
			}
			counts[id]++
		}
		maxKinds := 255
		kindBits := 8
		if zi > 0 {
			maxKinds = 15
			kindBits = 4
		}
		if len(order) > maxKinds {
			return "", fmt.Errorf("zone %d exceeds YGOMobile v1 unique-card limit (%d)", zi, maxKinds)
		}
		writeBits(&headBits, uint64(len(order)), kindBits)
		for _, id := range order {
			cnt := counts[id]
			if cnt < 1 || cnt > 3 || id > 0x7FFFFFF {
				return "", fmt.Errorf("card %d (count %d) not representable in YGOMobile v1", id, cnt)
			}
			writeBits(&dataBits, uint64(cnt), 2)
			writeBits(&dataBits, uint64(id), 27)
		}
	}
	bits := headBits.String() + dataBits.String()
	for len(bits)%8 != 0 {
		bits += "0"
	}
	raw := make([]byte, len(bits)/8)
	for i := range raw {
		var b byte
		for j := 0; j < 8; j++ {
			b <<= 1
			if bits[i*8+j] == '1' {
				b |= 1
			}
		}
		raw[i] = b
	}
	code := base64.RawURLEncoding.EncodeToString(raw)
	return "https://deck.ourygo.top/?ygotype=deck&v=1&d=" + code, nil
}

// ImportYGOMobileBitPacked decodes YGOMobile / deck.ourygo.top / duel-atlas v1 bit-packed URLs
// (e.g. https://deck.ourygo.top/?ygotype=deck&v=1&d=<base64url>).
func ImportYGOMobileBitPacked(raw string) (*Deck, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, fmt.Errorf("empty input")
	}
	var payload, version, name string
	if idx := strings.Index(s, "?"); idx >= 0 {
		if u, err := url.Parse(s); err == nil {
			q := u.Query()
			payload = strings.TrimSpace(q.Get("d"))
			version = strings.TrimSpace(q.Get("v"))
			name = strings.TrimSpace(q.Get("name"))
		}
	} else if strings.Contains(s, "d=") {
		if q, err := url.ParseQuery(s); err == nil {
			payload = strings.TrimSpace(q.Get("d"))
			version = strings.TrimSpace(q.Get("v"))
			name = strings.TrimSpace(q.Get("name"))
		}
	}
	if payload == "" {
		return nil, fmt.Errorf("missing YGOMobile v1 'd' payload")
	}
	if version != "" && version != "1" {
		return nil, fmt.Errorf("unsupported YGOMobile deck version %q", version)
	}
	b, err := decodeFlexBase64(payload)
	if err != nil || len(b) < 2 {
		return nil, fmt.Errorf("invalid YGOMobile base64 payload")
	}
	totalBits := len(b) * 8
	pos := 0
	nextBits := func(n int) (uint32, error) {
		if pos+n > totalBits {
			return 0, fmt.Errorf("YGOMobile bit-packed payload truncated")
		}
		var out uint32
		for i := 0; i < n; i++ {
			byteIdx := pos / 8
			bitIdx := 7 - (pos % 8)
			out = (out << 1) | uint32((b[byteIdx]>>uint(bitIdx))&1)
			pos++
		}
		return out, nil
	}
	var sizes [3]uint32
	if sizes[0], err = nextBits(8); err != nil {
		return nil, err
	}
	if sizes[1], err = nextBits(4); err != nil {
		return nil, err
	}
	if sizes[2], err = nextBits(4); err != nil {
		return nil, err
	}
	if name == "" {
		name = "YGOMobile Import"
	}
	d := &Deck{Name: SanitizeDeckName(name)}
	for z := 0; z < 3; z++ {
		for k := uint32(0); k < sizes[z]; k++ {
			cnt, err := nextBits(2)
			if err != nil {
				return nil, err
			}
			id, err := nextBits(27)
			if err != nil {
				return nil, err
			}
			if cnt == 0 || id == 0 {
				return nil, fmt.Errorf("invalid YGOMobile card entry (count=%d, id=%d)", cnt, id)
			}
			for c := uint32(0); c < cnt; c++ {
				switch z {
				case 0:
					d.Main = append(d.Main, id)
				case 1:
					d.Extra = append(d.Extra, id)
				case 2:
					d.Side = append(d.Side, id)
				}
			}
		}
	}
	rem := totalBits - pos
	if rem > 7 {
		return nil, fmt.Errorf("unexpected trailing bits in YGOMobile payload (%d)", rem)
	}
	for pos < totalBits {
		bit, _ := nextBits(1)
		if bit != 0 {
			return nil, fmt.Errorf("non-zero padding bits in YGOMobile payload")
		}
	}
	if len(d.Main)+len(d.Extra)+len(d.Side) == 0 {
		return nil, fmt.Errorf("YGOMobile deck is empty")
	}
	return d, nil
}

// ImportYGOMobileURL decodes YGOMobile / YGOPro web deck URLs such as:
// ygo://deck?main=123,456&extra=789&side=111 or https://ygom.top/...?...&main=...
func ImportYGOMobileURL(raw string) (*Deck, error) {
	s := strings.TrimSpace(raw)
	if !strings.Contains(s, "?") {
		return nil, fmt.Errorf("not a deck URL")
	}
	low := strings.ToLower(s)
	if !strings.HasPrefix(low, "ygo://") && !strings.HasPrefix(low, "ygodeck://") &&
		!strings.HasPrefix(low, "http://") && !strings.HasPrefix(low, "https://") {
		return nil, fmt.Errorf("unsupported URL scheme")
	}
	u, err := url.Parse(s)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	parseIDList := func(vals []string) []uint32 {
		var out []uint32
		for _, v := range vals {
			for _, tok := range strings.FieldsFunc(v, func(r rune) bool {
				return r == ',' || r == ' ' || r == ';' || r == '_' || r == '-'
			}) {
				if id, pErr := strconv.ParseUint(strings.TrimSpace(tok), 10, 32); pErr == nil && id > 0 {
					out = append(out, uint32(id))
				}
			}
		}
		return out
	}
	// Check embedded ydke query param first.
	if ydkeParam := q.Get("ydke"); ydkeParam != "" {
		return ImportYDKE(ydkeParam)
	}
	// Check YGOMobile v1 bit-packed deck payload (?ygotype=deck&v=1&d=...).
	if q.Get("d") != "" {
		if d, bpErr := ImportYGOMobileBitPacked(s); bpErr == nil {
			return d, nil
		}
	}
	mainIDs := parseIDList(q["main"])
	extraIDs := parseIDList(q["extra"])
	sideIDs := parseIDList(q["side"])
	if len(mainIDs) == 0 && len(extraIDs) == 0 && len(sideIDs) == 0 {
		return nil, fmt.Errorf("no deck query parameters found")
	}
	name := strings.TrimSpace(q.Get("name"))
	if name == "" {
		name = "YGOMobile Import"
	}
	return &Deck{
		Name:  SanitizeDeckName(name),
		Main:  mainIDs,
		Extra: extraIDs,
		Side:  sideIDs,
	}, nil
}

// ImportBase64YDK decodes plain Base64-encoded .ydk text (used by web deck builders like YGO_build).
func ImportBase64YDK(raw string) (*Deck, error) {
	s := strings.TrimSpace(raw)
	if len(s) < 12 || strings.ContainsAny(s, " \t\r\n#!") {
		return nil, fmt.Errorf("not a base64 ydk string")
	}
	b, err := decodeFlexBase64(s)
	if err != nil || len(b) < 8 {
		return nil, fmt.Errorf("invalid base64")
	}
	txt := string(b)
	low := strings.ToLower(txt)
	if !strings.Contains(low, "#main") && !strings.Contains(low, "#extra") && !strings.Contains(low, "!side") {
		return nil, fmt.Errorf("decoded payload is not ydk text")
	}
	d := &Deck{Name: "Base64 Import"}
	section := "main"
	for _, ln := range strings.Split(strings.ReplaceAll(txt, "\r\n", "\n"), "\n") {
		ln = strings.TrimSpace(ln)
		switch strings.ToLower(ln) {
		case "":
			continue
		case "#main":
			section = "main"
			continue
		case "#extra":
			section = "extra"
			continue
		case "!side":
			section = "side"
			continue
		}
		if strings.HasPrefix(ln, "#") {
			continue
		}
		id, pErr := strconv.ParseUint(ln, 10, 32)
		if pErr != nil || id == 0 {
			continue
		}
		switch section {
		case "extra":
			d.Extra = append(d.Extra, uint32(id))
		case "side":
			d.Side = append(d.Side, uint32(id))
		default:
			d.Main = append(d.Main, uint32(id))
		}
	}
	if len(d.Main) == 0 && len(d.Extra) == 0 && len(d.Side) == 0 {
		return nil, fmt.Errorf("base64 ydk is empty")
	}
	return d, nil
}

// ImportDeckText automatically detects and imports:
// 1. Local .ydk file path
// 2. YDKE URI (ydke://main!extra!side!, including embedded inside a URL or message)
// 3. YGOMobile / web deck URL (ygo://deck?main=...&extra=...&side=...)
// 4. YGO Omega Base64 compressed deck string
// 5. Base64-encoded .ydk text
// 6. Raw .ydk text (#main / #extra / !side + passcodes)
// 7. Plain-text card list (e.g. "3x Cyber Dragon", "2 Ash Blossom & Joyous Spring", or raw passcodes)
func ImportDeckText(raw string, db *CardDB) (*Deck, string, error) {
	d, kind, err := parseDeckText(raw, db)
	if err == nil {
		db.ResolveDeckIDs(d)
	}
	return d, kind, err
}

func parseDeckText(raw string, db *CardDB) (*Deck, string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, "", fmt.Errorf("paste a YDKE link, YGOMobile URL, Omega/Base64 code, .ydk text, or card list")
	}

	// 1. Direct local .ydk file path
	unquoted := strings.Trim(trimmed, `"'`)
	if !strings.ContainsAny(unquoted, "\r\n") && strings.HasSuffix(strings.ToLower(unquoted), ".ydk") {
		if st, err := os.Stat(unquoted); err == nil && !st.IsDir() {
			d, err := LoadDeck(unquoted)
			if err != nil {
				return nil, "", err
			}
			return d, "YDK File", nil
		}
	}

	// 2. YDKE URI (exact or embedded in URL/chat text)
	if strings.Contains(strings.ToLower(trimmed), "ydke://") {
		d, err := ImportYDKE(trimmed)
		if err != nil {
			return nil, "", err
		}
		return d, "YDKE", nil
	}

	// 3. YGOMobile / web query URL (including YGOMobile v1 bit-packed ?v=1&d=...)
	if d, err := ImportYGOMobileBitPacked(trimmed); err == nil {
		return d, "YGOMobile v1", nil
	}
	if d, err := ImportYGOMobileURL(trimmed); err == nil {
		return d, "YGOMobile URL", nil
	}

	// 4. YGO Omega Base64 compressed code
	if d, err := ImportOmegaBase64(trimmed, db); err == nil {
		return d, "Omega Base64", nil
	}

	// 5. Base64-encoded .ydk text
	if d, err := ImportBase64YDK(trimmed); err == nil {
		return d, "Base64 YDK", nil
	}

	// 6 & 7. Line-by-line .ydk text OR plain multi-language card name / alias / passcode list
	nameLookup := map[string]uint32{}
	addLookup := func(key string, id uint32) {
		k := FoldChineseQuery(key)
		if k == "" || id == 0 {
			return
		}
		if prev, exists := nameLookup[k]; !exists || id < prev {
			nameLookup[k] = id
		}
	}
	if db != nil {
		for id, c := range db.Cards {
			if c == nil {
				continue
			}
			addLookup(c.Name, id)
			addLookup(c.NameEN, id)
			addLookup(c.NameZH, id)
			addLookup(c.NameJA, id)
			addLookup(c.NameCNNw, id)
			addLookup(c.NameCNOfficial, id)
			addLookup(c.NameCNMD, id)
		}
		for id, c := range db.Cards {
			if c == nil {
				continue
			}
			for _, al := range c.CNAliases {
				k := FoldChineseQuery(al)
				if k != "" {
					if _, exists := nameLookup[k]; !exists {
						nameLookup[k] = id
					}
				}
			}
		}
	}
	for id, aliases := range CommunityAliases() {
		for _, al := range aliases {
			k := FoldChineseQuery(al)
			if k != "" {
				if _, exists := nameLookup[k]; !exists {
					nameLookup[k] = id
				}
			}
		}
	}
	resolveName := func(s string) (uint32, bool) {
		k := FoldChineseQuery(s)
		if k == "" {
			return 0, false
		}
		if id, ok := nameLookup[k]; ok {
			return id, true
		}
		if ids := LookupCommunityAlias(k); len(ids) > 0 {
			return ids[0], true
		}
		return 0, false
	}

	// Normalize full-width digits (０-９ -> 0-9) and expand inline multi-passcode lines.
	normalized := normalizeFullWidthDigits(strings.TrimPrefix(trimmed, "\uFEFF"))
	rawLines := strings.Split(strings.ReplaceAll(normalized, "\r\n", "\n"), "\n")
	lines := make([]string, 0, len(rawLines))
	for _, rl := range rawLines {
		t := strings.TrimSpace(rl)
		if inlinePasscodesRe.MatchString(t) {
			for _, tok := range strings.FieldsFunc(t, func(r rune) bool {
				return r == ' ' || r == '\t' || r == ',' || r == '，' || r == ';' || r == '；' || r == '、'
			}) {
				if tok != "" {
					lines = append(lines, tok)
				}
			}
			continue
		}
		lines = append(lines, rl)
	}

	d := &Deck{Name: "Imported Deck"}
	section := "main"
	isYDK := false
	for _, line := range lines {
		line = strings.TrimSpace(line)
		line = strings.TrimLeft(line, "-•*· ")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		low := strings.ToLower(line)
		switch {
		case strings.HasPrefix(low, "#main"):
			section = "main"
			isYDK = true
			continue
		case strings.HasPrefix(low, "#extra"):
			section = "extra"
			isYDK = true
			continue
		case strings.HasPrefix(low, "!side") || strings.HasPrefix(low, "！side"):
			section = "side"
			isYDK = true
			continue
		case strings.HasPrefix(low, "#") || strings.HasPrefix(low, "//"):
			continue
		}
		head := normalizeSectionHeader(line)
		switch head {
		case "main", "maindeck", "主卡", "主卡组", "主牌组", "メインデッキ":
			section = "main"
			continue
		case "extra", "extradeck", "额外", "额外卡组", "额外牌组", "エクストラデッキ":
			section = "extra"
			continue
		case "side", "sidedeck", "副卡组", "备牌", "副牌组", "サイドデッキ":
			section = "side"
			continue
		case "monster", "monsters", "monstercards", "spell", "spells", "spellcards", "trap", "traps", "trapcards",
			"怪兽", "怪兽卡", "魔法", "魔法卡", "陷阱", "陷阱卡", "モンスターカード", "魔法カード", "罠カード":
			section = "main"
			continue
		}

		// Bare passcode? (4-9 digits, or any positive integer inside explicit YDK sections)
		if id, err := strconv.ParseUint(line, 10, 32); err == nil && id > 0 && (isYDK || id >= 1000) {
			addImportedCard(d, uint32(id), section, 1, db)
			continue
		}

		// Exact card-name or community-alias match first so names starting with digits
		// (e.g. "7 Colored Fish" or "39" -> Utopia) are not misparsed as copy counts.
		if id, ok := resolveName(line); ok {
			addImportedCard(d, id, section, 1, db)
			continue
		}

		// "3x Card Name" / "3 Card Name" / "Card Name x3" / "Card Name (3)" / "灰流丽 ×3"
		m := cardLineRe.FindStringSubmatch(line)
		if len(m) == 5 {
			cnt := 1
			for _, grp := range []string{m[1], m[3], m[4]} {
				if grp != "" {
					if n, err := strconv.Atoi(grp); err == nil && n > 0 && n <= 3 {
						cnt = n
						break
					}
				}
			}
			body := strings.TrimSpace(m[2])
			if id, err := strconv.ParseUint(body, 10, 32); err == nil && id > 0 && id >= 1000 {
				addImportedCard(d, uint32(id), section, cnt, db)
				continue
			}
			if id, ok := resolveName(body); ok {
				addImportedCard(d, id, section, cnt, db)
				continue
			}
		}
	}

	if len(d.Main) == 0 && len(d.Extra) == 0 && len(d.Side) == 0 {
		return nil, "", fmt.Errorf("could not recognize deck format (supported: ydke://, Omega base64, .ydk, or card list)")
	}
	kind := "Card List"
	if isYDK {
		kind = "YDK Text"
	}
	return d, kind, nil
}

func addImportedCard(d *Deck, id uint32, section string, count int, db *CardDB) {
	target := section
	if target == "main" && db != nil {
		if c := db.Cards[db.localID(id)]; c != nil && c.IsExtra() {
			target = "extra"
		}
	}
	for i := 0; i < count; i++ {
		switch target {
		case "extra":
			if len(d.Extra) < 15 {
				d.Extra = append(d.Extra, id)
			}
		case "side":
			if len(d.Side) < 15 {
				d.Side = append(d.Side, id)
			}
		default:
			if len(d.Main) < 60 {
				d.Main = append(d.Main, id)
			}
		}
	}
}

func normalizeFullWidthDigits(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r >= '０' && r <= '９' {
			b.WriteByte(byte('0' + (r - '０')))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func normalizeSectionHeader(line string) string {
	folded := FoldChineseQuery(line)
	var b strings.Builder
	for _, r := range folded {
		switch r {
		case ' ', '\t', '【', '】', '[', ']', '#', '!', '！', ':', '：':
			continue
		default:
			b.WriteRune(r)
		}
	}
	return sectionCountTailRe.ReplaceAllString(b.String(), "")
}

func decodeFlexBase64(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	// Support both standard (+/) and URL-safe (-_) base64, padded or unpadded
	s = strings.ReplaceAll(s, "-", "+")
	s = strings.ReplaceAll(s, "_", "/")
	if rem := len(s) % 4; rem != 0 {
		s += strings.Repeat("=", 4-rem)
	}
	return base64.StdEncoding.DecodeString(s)
}
