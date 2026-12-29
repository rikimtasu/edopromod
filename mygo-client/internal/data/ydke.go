package data

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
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
			if c := db.Cards[id]; c != nil && c.IsExtra() {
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

var cardLineRe = regexp.MustCompile(`^(?:(\d+)\s*[xX×]?\s+)?(.+?)(?:\s*[xX×]\s*(\d+))?$`)

// ImportDeckText automatically detects and imports:
// 1. Local .ydk file path
// 2. YDKE URI (ydke://main!extra!side!, including embedded inside a URL or message)
// 3. YGO Omega Base64 compressed deck string
// 4. Raw .ydk text (#main / #extra / !side + passcodes)
// 5. Plain-text card list (e.g. "3x Cyber Dragon", "2 Ash Blossom & Joyous Spring", or raw passcodes)
func ImportDeckText(raw string, db *CardDB) (*Deck, string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, "", fmt.Errorf("paste a YDKE link, Omega code, .ydk text, or card list")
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

	// 3. YGO Omega Base64 compressed code
	if d, err := ImportOmegaBase64(trimmed, db); err == nil {
		return d, "Omega Base64", nil
	}

	// 4 & 5. Line-by-line .ydk text OR plain card name / passcode list
	nameLookup := map[string]uint32{}
	if db != nil {
		for id, c := range db.Cards {
			if c == nil || c.Name == "" {
				continue
			}
			key := strings.ToLower(strings.TrimSpace(c.Name))
			if prev, exists := nameLookup[key]; !exists || id < prev {
				nameLookup[key] = id
			}
		}
	}

	d := &Deck{Name: "Imported Deck"}
	section := "main"
	isYDK := false
	lines := strings.Split(strings.ReplaceAll(trimmed, "\r\n", "\n"), "\n")
	for _, line := range lines {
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
		case strings.HasPrefix(low, "!side"):
			section = "side"
			isYDK = true
			continue
		case strings.HasPrefix(low, "#"):
			continue
		case strings.HasPrefix(low, "main deck") || low == "main:" || low == "main":
			section = "main"
			continue
		case strings.HasPrefix(low, "extra deck") || low == "extra:" || low == "extra":
			section = "extra"
			continue
		case strings.HasPrefix(low, "side deck") || low == "side:" || low == "side":
			section = "side"
			continue
		case strings.HasPrefix(low, "monster:") || strings.HasPrefix(low, "spell:") || strings.HasPrefix(low, "trap:"):
			section = "main"
			continue
		}

		// Bare passcode?
		if id, err := strconv.ParseUint(line, 10, 32); err == nil && id > 0 {
			addImportedCard(d, uint32(id), section, 1, db)
			continue
		}

		// Exact card-name match first so names starting with digits (e.g. "7 Colored Fish")
		// are not misparsed as a leading copy count.
		if id, ok := nameLookup[strings.ToLower(line)]; ok {
			addImportedCard(d, id, section, 1, db)
			continue
		}

		// "3x Card Name" / "3 Card Name" / "Card Name x3"
		m := cardLineRe.FindStringSubmatch(line)
		if len(m) == 4 {
			cnt := 1
			if m[1] != "" {
				if n, err := strconv.Atoi(m[1]); err == nil && n > 0 && n <= 3 {
					cnt = n
				}
			} else if m[3] != "" {
				if n, err := strconv.Atoi(m[3]); err == nil && n > 0 && n <= 3 {
					cnt = n
				}
			}
			body := strings.TrimSpace(m[2])
			if id, err := strconv.ParseUint(body, 10, 32); err == nil && id > 0 {
				addImportedCard(d, uint32(id), section, cnt, db)
				continue
			}
			if id, ok := nameLookup[strings.ToLower(body)]; ok {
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
		if c := db.Cards[id]; c != nil && c.IsExtra() {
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
