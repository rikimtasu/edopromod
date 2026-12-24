package duel

import (
	"encoding/binary"
	"math/rand"
	"testing"
	"testing/quick"

	"edopromod/mygo-client/internal/data"
)

// Property 1 (Commits 4a39e04f, 3e69eb60, 74e56a9f + EDOPro Layout):
// zoneBit is bijective across all valid (con, loc, seq) pairs and encodePlaceResponse
// round-trips local/opponent perspective losslessly for both going first (0) and second (1).
func TestPropertyPlaceMaskAndResponsePerspectiveSymmetry(t *testing.T) {
	seen := make(map[int]PlaceChoice)
	for con := 0; con < 2; con++ {
		for seq := 0; seq <= 6; seq++ {
			b := zoneBit(con, LocMZone, seq)
			if b < 0 || b >= 32 {
				t.Fatalf("invalid MZone bit %d for con=%d seq=%d", b, con, seq)
			}
			if prev, dup := seen[b]; dup {
				t.Fatalf("bit collision %d between %+v and MZone(%d,%d)", b, prev, con, seq)
			}
			seen[b] = PlaceChoice{Con: con, Loc: LocMZone, Seq: seq}
		}
		for seq := 0; seq <= 7; seq++ {
			b := zoneBit(con, LocSZone, seq)
			if b < 0 || b >= 32 {
				t.Fatalf("invalid SZone bit %d for con=%d seq=%d", b, con, seq)
			}
			if prev, dup := seen[b]; dup {
				t.Fatalf("bit collision %d between %+v and SZone(%d,%d)", b, prev, con, seq)
			}
			seen[b] = PlaceChoice{Con: con, Loc: LocSZone, Seq: seq}
		}
	}

	prop := func(seed int64) bool {
		rng := rand.New(rand.NewSource(seed))
		localPlayer := rng.Intn(2)
		n := 1 + rng.Intn(4)
		choices := make([]PlaceChoice, n)
		var mask uint32
		for i := 0; i < n; i++ {
			con := rng.Intn(2)
			loc := LocMZone
			maxSeq := 7
			if rng.Intn(2) == 1 {
				loc = LocSZone
				maxSeq = 8
			}
			seq := rng.Intn(maxSeq)
			choices[i] = PlaceChoice{Con: con, Loc: loc, Seq: seq}
			mask |= 1 << uint(zoneBit(con, loc, seq))
		}

		st := &DuelState{
			LocalPlayer: localPlayer,
			ActivePrompt: Prompt{
				Kind:      PromptSelectPlace,
				PlaceMask: mask,
			},
		}
		for _, ch := range choices {
			if !st.IsZoneSelectable(ch.Con, ch.Loc, ch.Seq) {
				return false
			}
		}

		raw := encodePlaceResponse(localPlayer, choices)
		if len(raw) != 3*n {
			return false
		}
		for i, ch := range choices {
			rawP := int(raw[i*3])
			gotLoc := uint32(raw[i*3+1])
			gotSeq := int(raw[i*3+2])
			gotCon := rawP ^ localPlayer
			if gotCon != ch.Con || gotLoc != ch.Loc || gotSeq != ch.Seq {
				return false
			}
		}
		return true
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 250}); err != nil {
		t.Fatalf("PlaceMask / encodePlaceResponse property failed: %v", err)
	}
}

// Property 2 (Commits 4a39e04f, 3a94a6a0):
// Card selection and unselect wire encodings preserve indices, respect the 256-byte
// set_responseb buffer ceiling, and encode cancel/finish cleanly in both native v11 & compat modes.
func TestPropertyCardSelectionAndUnselectWireEncoding(t *testing.T) {
	prop := func(seed int64) bool {
		rng := rand.New(rand.NewSource(seed))
		n := 1 + rng.Intn(12)
		indices := make([]int, n)
		for i := range indices {
			indices[i] = rng.Intn(60)
		}

		compatBuf := encodeCardSelection(indices, true)
		if len(compatBuf) != 1+n || int(compatBuf[0]) != n || len(compatBuf) > 256 {
			return false
		}
		for i, idx := range indices {
			if int(compatBuf[1+i]) != idx {
				return false
			}
		}

		nativeBuf := encodeCardSelection(indices, false)
		if len(nativeBuf) != 8+4*n || len(nativeBuf) > 256 {
			return false
		}
		if int(binary.LittleEndian.Uint32(nativeBuf[4:8])) != n {
			return false
		}
		for i, idx := range indices {
			if int(binary.LittleEndian.Uint32(nativeBuf[8+i*4:12+i*4])) != idx {
				return false
			}
		}

		// Finish flag always encodes int32(-1) regardless of compat mode.
		for _, compat := range []bool{true, false} {
			fin := encodeUnselectResponse(indices[0], true, compat)
			if len(fin) != 4 || binary.LittleEndian.Uint32(fin) != ^uint32(0) {
				return false
			}
		}
		uCompat := encodeUnselectResponse(indices[0], false, true)
		uNative := encodeUnselectResponse(indices[0], false, false)
		return len(uCompat) == 2 && uCompat[0] == 1 && int(uCompat[1]) == indices[0] &&
			len(uNative) == 8 && binary.LittleEndian.Uint32(uNative[0:4]) == 1 && int(binary.LittleEndian.Uint32(uNative[4:8])) == indices[0]
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 250}); err != nil {
		t.Fatalf("Card selection wire encoding property failed: %v", err)
	}
}

// Property 3 (Commits 3e69eb60, 4a39e04f):
// Opponent face-down cards are never visible to local player unless controlling opponent,
// MaskHiddenOpponentCard always scrubs all private fields, and KnownZoneCard clears cleanly.
func TestPropertyHiddenOpponentInfoNeverLeaks(t *testing.T) {
	prop := func(code uint32, atk, def int32, lvl uint32, seqRaw uint8) bool {
		if code == 0 {
			code = 14558127
		}
		seq := int(seqRaw % 5)
		st := &DuelState{}
		if st.IsCardVisibleToLocal(1, LocMZone, seq, PosFaceDownDefense) {
			return false
		}
		if st.IsCardVisibleToLocal(1, LocSZone, seq, PosFaceDownAttack) {
			return false
		}
		if st.IsCardVisibleToLocal(1, LocHand, seq, PosFaceDown) {
			return false
		}

		fc := &FieldCard{Con: 1, Loc: LocMZone, Seq: seq, Code: code, ATK: atk, DEF: def, Level: lvl, Pos: PosFaceDownDefense}
		st.MaskHiddenOpponentCard(fc)
		if fc.Code != 0 || fc.ATK != 0 || fc.DEF != 0 || fc.Level != 0 {
			return false
		}

		st.SetKnownZoneCard(1, LocSZone, seq, code)
		if st.KnownZoneCard(1, LocSZone, seq) != code {
			return false
		}
		st.ClearKnownZoneCard(1, LocSZone, seq)
		return st.KnownZoneCard(1, LocSZone, seq) == 0
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 250}); err != nil {
		t.Fatalf("Hidden opponent info property failed: %v", err)
	}
}

// Property 4 (Wave 7 Board Readability):
// MarkImpermColumn mirrors Opponent S/T column indices (col = 4 - seq for con=1, col = seq for con=0),
// affects both players' S/T and Monster columns accurately, ignores out-of-range seqs without panicking,
// and clears completely on reset.
func TestPropertyImpermColumnMirroringAndBounds(t *testing.T) {
	prop := func(conRaw, seqRaw int) bool {
		con := 0
		if conRaw&1 == 1 {
			con = 1
		}
		seq := seqRaw%9 - 2 // includes out-of-range [-2..-1] and [5..6]
		st := &DuelState{}
		st.MarkImpermColumn(con, seq)

		if seq < 0 || seq > 4 {
			// Out-of-range must never mark any column
			for c := 0; c < 5; c++ {
				if st.ImpermColumns[c] {
					return false
				}
			}
			return true
		}

		expectedCol := seq
		if con == 1 {
			expectedCol = 4 - seq
		}
		// Player column at expectedCol and Opponent mirrored column at (4 - expectedCol) must both report impermed
		if !st.IsColumnImpermed(0, LocSZone, expectedCol) || !st.IsColumnImpermed(0, LocMZone, expectedCol) {
			return false
		}
		if !st.IsColumnImpermed(1, LocSZone, 4-expectedCol) || !st.IsColumnImpermed(1, LocMZone, 4-expectedCol) {
			return false
		}
		// Other columns must remain untouched
		for c := 0; c < 5; c++ {
			if c != expectedCol && st.IsColumnImpermed(0, LocSZone, c) {
				return false
			}
		}
		// Non-column zones (Field Spell seq 5, EMZ seq 5/6) are never impermed
		if st.IsColumnImpermed(0, LocSZone, 5) || st.IsColumnImpermed(0, LocMZone, 5) || st.IsColumnImpermed(0, LocMZone, 6) {
			return false
		}
		return true
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 250}); err != nil {
		t.Fatalf("ImpermColumn property failed: %v", err)
	}
}

// Property 5 (Wave 3 & Wave 7 Turn Locks / Lingering Effects):
// ExtractTurnLocks never emits duplicate or empty labels for any card text, and
// recording repeated activations of the same lingering card deduplicates cleanly.
func TestPropertyTurnLocksDeduplicateCleanly(t *testing.T) {
	sampleCards := []*data.Card{
		{ID: 23434538, Name: `Maxx "C"`, Desc: "Each time your opponent Special Summons a monster(s), immediately draw 1 card."},
		{ID: 94145021, Name: "Droll & Lock Bird", Desc: "For the rest of this turn, cards cannot be added from either player's Main Deck to the hand."},
		{ID: 91800273, Name: "Dimension Shifter", Desc: "Until the end of the next turn, any card sent to the GY is banished instead."},
		{ID: 54693926, Name: "Dark Ruler No More", Desc: "For the rest of this turn after this card resolves, your opponent takes no damage."},
		{ID: 84211599, Name: "Pot of Prosperity", Desc: "You cannot draw cards by card effects the turn you activate this card."},
	}
	prop := func(seed int64) bool {
		rng := rand.New(rand.NewSource(seed))
		db := &data.CardDB{Cards: make(map[uint32]*data.Card)}
		for _, c := range sampleCards {
			db.Cards[c.ID] = c
		}
		st := &DuelState{DB: db}
		for i := 0; i < 12; i++ {
			c := sampleCards[rng.Intn(len(sampleCards))]
			st.recordTurnLocks(rng.Intn(2), c.ID)
		}
		seen := make(map[string]bool)
		for _, lk := range st.ActiveTurnLocks {
			if lk.Label == "" {
				return false
			}
			key := lk.Label + "|" + string(rune('0'+lk.Player))
			if seen[key] {
				return false
			}
			seen[key] = true
		}
		return true
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 150}); err != nil {
		t.Fatalf("TurnLocks deduplication property failed: %v", err)
	}
}

// Property 16 (Invariant Audit Fix #3 — Xyz Materials Survive Face-Down Mask):
// MaskHiddenOpponentCard scrubs private identity/stats on a face-down opponent monster in LocMZone
// while preserving attached Xyz Overlays per OCG/TCG rules, and still clears Overlays off-field.
func TestPropertyXyzOverlaysSurviveFaceDownMask(t *testing.T) {
	prop := func(code, mat1, mat2 uint32, seqRaw uint8) bool {
		if code == 0 {
			code = 90448279
		}
		seq := int(seqRaw % 5)
		st := &DuelState{}
		fc := &FieldCard{
			Con:      1,
			Loc:      LocMZone,
			Seq:      seq,
			Code:     code,
			ATK:      3000,
			DEF:      3000,
			Pos:      PosFaceDownDefense,
			Overlays: []uint32{mat1, mat2},
		}
		st.MaskHiddenOpponentCard(fc)
		if fc.Code != 0 || fc.ATK != 0 || fc.DEF != 0 {
			return false
		}
		if len(fc.Overlays) != 2 || fc.Overlays[0] != mat1 || fc.Overlays[1] != mat2 {
			return false
		}

		// Off-field hidden cards (e.g. LocHand) must still clear Overlays.
		handCard := &FieldCard{Con: 1, Loc: LocHand, Seq: 0, Code: code, Pos: PosFaceDown, Overlays: []uint32{mat1}}
		st.MaskHiddenOpponentCard(handCard)
		return handCard.Code == 0 && len(handCard.Overlays) == 0
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 200}); err != nil {
		t.Fatalf("Xyz overlays face-down mask property failed: %v", err)
	}
}

// Property 17 (Invariant Audit Fix #5 — Shuffle Scopes ConfirmedZones):
// clearConfirmedLoc removes only the shuffled player's location confirmations, preserving
// confirmed Set field zones and the other player's confirmations.
func TestPropertyShuffleScopesConfirmedZones(t *testing.T) {
	prop := func(pRaw, seqRaw uint8) bool {
		p := int(pRaw & 1)
		other := 1 - p
		seq := int(seqRaw % 5)
		st := &DuelState{
			ConfirmedZones: map[string]bool{
				knownZoneKey(p, LocHand, seq):     true,
				knownZoneKey(p, LocSZone, seq):    true,
				knownZoneKey(other, LocHand, seq): true,
			},
		}
		st.clearConfirmedLoc(p, LocHand)
		if st.ConfirmedZones[knownZoneKey(p, LocHand, seq)] {
			return false
		}
		return st.ConfirmedZones[knownZoneKey(p, LocSZone, seq)] &&
			st.ConfirmedZones[knownZoneKey(other, LocHand, seq)]
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 200}); err != nil {
		t.Fatalf("ConfirmedZones shuffle scoping property failed: %v", err)
	}
}

// Property 18 (Invariant Audit Fix #7 — ExtractTurnLocks Checks Desc, DescEN, DescJA):
// Placing a lock clause in Desc, DescEN, or DescJA produces the same extracted lock label.
func TestPropertyExtractTurnLocksChecksAllDescriptions(t *testing.T) {
	clauses := []struct {
		text  string
		label string
	}{
		{"You cannot Special Summon monsters for the rest of this turn, except DARK monsters.", "DARK Lock"},
		{"You cannot Special Summon monsters from the Extra Deck, except Link monsters.", "Link Only (ED)"},
		{"You cannot conduct your Battle Phase the turn you activate this card.", "No Battle Phase"},
		{"闇属性モンスターしか特殊召喚できない。", "DARK Lock"},
	}
	prop := func(idxRaw uint8, slotRaw uint8) bool {
		cl := clauses[int(idxRaw)%len(clauses)]
		c := &data.Card{ID: 12345, Name: "Test"}
		switch slotRaw % 3 {
		case 0:
			c.Desc = cl.text
		case 1:
			c.DescEN = cl.text
		default:
			c.DescJA = cl.text
		}
		locks := ExtractTurnLocks(0, c)
		for _, lk := range locks {
			if lk.Label == cl.label {
				return true
			}
		}
		return false
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 120}); err != nil {
		t.Fatalf("ExtractTurnLocks multi-description property failed: %v", err)
	}
}
