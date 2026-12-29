package duel

import (
	"encoding/binary"
	"fmt"
	"sort"
	"strings"

	"edopromod/mygo-client/internal/data"
)

// ExtractedReplayDeck holds one player's Main & Extra deck extracted from a replay.
// Partial is false for full decklists (embedded YRP1/YRP2/0xFE/0xE7 or full LocDeck stream updates),
// and true when reconstructed from cards revealed/played during the duel.
type ExtractedReplayDeck struct {
	Seat       int
	PlayerName string
	Main       []uint32
	Extra      []uint32
	Partial    bool
	Source     string // "embedded", "stream", or "observed"
}

func (rf *ReplayFile) playerNameForSeat(seat int) string {
	if rf != nil && seat >= 0 && seat < len(rf.Players) && strings.TrimSpace(rf.Players[seat]) != "" {
		return rf.Players[seat]
	}
	return fmt.Sprintf("P%d", seat+1)
}

// ExtractDecks returns decklists for the players in a replay using a 3-tier strategy:
//  1. Embedded full decks (YRP1, YRP2, or .yrpX 0xFE/0xE7 footer).
//  2. Full opening MsgUpdateData packets for LocDeck / LocExtra when every card code is revealed.
//  3. Observed (partial) deck reconstruction from all revealed cards played/moved/summoned per seat.
func (rf *ReplayFile) ExtractDecks(db *data.CardDB) []ExtractedReplayDeck {
	if rf == nil {
		return nil
	}

	// Tier 1: Embedded full decks.
	if len(rf.Decks) > 0 {
		var out []ExtractedReplayDeck
		for i, rd := range rf.Decks {
			if len(rd.Main) == 0 && len(rd.Extra) == 0 {
				continue
			}
			out = append(out, ExtractedReplayDeck{
				Seat:       i,
				PlayerName: rf.playerNameForSeat(i),
				Main:       append([]uint32(nil), rd.Main...),
				Extra:      append([]uint32(nil), rd.Extra...),
				Partial:    false,
				Source:     "embedded",
			})
		}
		if len(out) > 0 {
			return out
		}
	}

	if len(rf.Packets) == 0 {
		return nil
	}

	// Tier 2: Check opening MsgUpdateData packets for full LocDeck / LocExtra per raw seat.
	var streamMain [2][]uint32
	var streamExtra [2][]uint32
	var gotStreamMain [2]bool
	var gotStreamExtra [2]bool
	parserState := &DuelState{DB: db, RevealAll: true, IsReplay: true, CompatMode: rf.IsCompatStream}

	for _, pkt := range rf.Packets {
		if pkt.Type == MsgNewTurn {
			// Opening deck queries arrive before Turn 1 starts.
			if gotStreamMain[0] && gotStreamMain[1] {
				break
			}
		}
		if pkt.Type != MsgUpdateData || len(pkt.Data) < 3 {
			continue
		}
		rawP := int(pkt.Data[0])
		loc := uint32(pkt.Data[1])
		if rawP < 0 || rawP > 1 || (loc != LocDeck && loc != LocExtra) {
			continue
		}
		if loc == LocDeck && gotStreamMain[rawP] {
			continue
		}
		if loc == LocExtra && gotStreamExtra[rawP] {
			continue
		}
		payload := pkt.Data[2:]
		var cards []*FieldCard
		if rf.IsCompatStream {
			cards = parserState.parseCompatQueryList(rawP, loc, payload)
		} else {
			if len(payload) >= 4 && int(binary.LittleEndian.Uint32(payload)) == len(payload)-4 {
				payload = payload[4:]
			}
			cards = parserState.parseNativeTLVList(rawP, loc, payload)
		}
		if len(cards) == 0 {
			continue
		}
		allKnown := true
		codes := make([]uint32, 0, len(cards))
		for _, fc := range cards {
			if fc == nil || fc.Code == 0 {
				allKnown = false
				break
			}
			codes = append(codes, fc.Code)
		}
		if !allKnown {
			continue
		}
		if loc == LocDeck && len(codes) >= 20 {
			streamMain[rawP] = codes
			gotStreamMain[rawP] = true
		} else if loc == LocExtra {
			streamExtra[rawP] = codes
			gotStreamExtra[rawP] = true
		}
	}

	// Tier 3: Reconstruct observed decks for any seat without a full opening deck stream.
	var maxCopies [2]map[uint32]int
	needObserved := !gotStreamMain[0] || !gotStreamMain[1]
	if needObserved {
		maxCopies[0] = make(map[uint32]int)
		maxCopies[1] = make(map[uint32]int)

		st := rf.newState(db, rf.Name, rf.playerNameForSeat(0), rf.playerNameForSeat(1))
		recordAtLeastOne := func(seat int, code uint32) {
			if seat < 0 || seat > 1 || code == 0 {
				return
			}
			if maxCopies[seat][code] < 1 {
				maxCopies[seat][code] = 1
			}
		}

		for _, pkt := range rf.Packets {
			st.ApplyMessage(pkt.Type, pkt.Data, rf.IsCompatStream)

			// Count simultaneous visible instances per seat across all zones (including Xyz overlays)
			// so moving/reviving the same single copy does not overcount.
			for mappedP := 0; mappedP < 2; mappedP++ {
				seat := mappedP ^ st.LocalPlayer
				if seat < 0 || seat > 1 || gotStreamMain[seat] {
					continue
				}
				cur := make(map[uint32]int)
				addCard := func(fc *FieldCard) {
					if fc == nil {
						return
					}
					if fc.Code != 0 {
						cur[fc.Code]++
					}
					for _, ov := range fc.Overlays {
						if ov != 0 {
							cur[ov]++
						}
					}
				}
				for _, fc := range st.Hand[mappedP] {
					addCard(fc)
				}
				for _, fc := range st.MZone[mappedP] {
					addCard(fc)
				}
				for _, fc := range st.SZone[mappedP] {
					addCard(fc)
				}
				for _, fc := range st.Grave[mappedP] {
					addCard(fc)
				}
				for _, fc := range st.Removed[mappedP] {
					addCard(fc)
				}
				for _, fc := range st.Extra[mappedP] {
					addCard(fc)
				}
				for code, cnt := range cur {
					if cnt > maxCopies[seat][code] {
						maxCopies[seat][code] = cnt
					}
				}
			}

			// Catch cards briefly activated/revealed (e.g., hand/deck reveals) that may not remain visible.
			for _, cl := range st.ChainStack {
				seat := cl.Con ^ st.LocalPlayer
				if seat >= 0 && seat <= 1 && !gotStreamMain[seat] {
					recordAtLeastOne(seat, cl.Code)
				}
			}
		}
	}

	var out []ExtractedReplayDeck
	for seat := 0; seat < 2; seat++ {
		if gotStreamMain[seat] {
			out = append(out, ExtractedReplayDeck{
				Seat:       seat,
				PlayerName: rf.playerNameForSeat(seat),
				Main:       streamMain[seat],
				Extra:      streamExtra[seat],
				Partial:    false,
				Source:     "stream",
			})
			continue
		}
		if len(maxCopies[seat]) == 0 {
			continue
		}
		mainCards, extraCards := buildObservedDeckLists(maxCopies[seat], db)
		if len(mainCards) == 0 && len(extraCards) == 0 {
			continue
		}
		out = append(out, ExtractedReplayDeck{
			Seat:       seat,
			PlayerName: rf.playerNameForSeat(seat),
			Main:       mainCards,
			Extra:      extraCards,
			Partial:    true,
			Source:     "observed",
		})
	}
	return out
}

func buildObservedDeckLists(counts map[uint32]int, db *data.CardDB) (main, extra []uint32) {
	type entry struct {
		code  uint32
		count int
		order int // 0=monster, 1=spell, 2=trap, 3=unknown
		extra bool
	}
	entries := make([]entry, 0, len(counts))
	for code, cnt := range counts {
		if code == 0 || cnt <= 0 {
			continue
		}
		if cnt > 3 {
			cnt = 3
		}
		ord := 3
		isExtra := false
		if db != nil {
			if c := db.Cards[code]; c != nil {
				const typeSkillBit uint32 = 0x08000000
				if c.Type&data.TypeToken != 0 || c.Type&typeSkillBit != 0 {
					continue
				}
				isExtra = c.IsExtra()
				switch {
				case c.IsMonster():
					ord = 0
				case c.IsSpell():
					ord = 1
				case c.IsTrap():
					ord = 2
				}
			}
		}
		entries = append(entries, entry{code: code, count: cnt, order: ord, extra: isExtra})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].order != entries[j].order {
			return entries[i].order < entries[j].order
		}
		return entries[i].code < entries[j].code
	})
	for _, e := range entries {
		for k := 0; k < e.count; k++ {
			if e.extra {
				extra = append(extra, e.code)
			} else {
				main = append(main, e.code)
			}
		}
	}
	return main, extra
}

// OpponentSeat determines which replay seat (0 or 1) represents the opponent.
// It checks local player aliases (nickname, streaming alias), auto-save filename "<local>_vs_<opp>",
// and finally the MsgStart bottom-seat perspective.
func (rf *ReplayFile) OpponentSeat(localNames ...string) int {
	if rf == nil {
		return 1
	}

	// 1. Auto-save filename pattern: "..._<local>_vs_<opp>" (matches exact seat names when distinct).
	if len(rf.Players) >= 2 && strings.Contains(rf.Name, "_vs_") {
		parts := strings.Split(rf.Name, "_vs_")
		if len(parts) == 2 {
			oppHint := strings.TrimSpace(parts[1])
			p0 := strings.TrimSpace(rf.Players[0])
			p1 := strings.TrimSpace(rf.Players[1])
			if oppHint != "" && !strings.EqualFold(p0, p1) {
				s0 := data.SanitizeDeckName(p0)
				s1 := data.SanitizeDeckName(p1)
				m0 := strings.EqualFold(p0, oppHint) || (s0 != "" && strings.EqualFold(s0, oppHint))
				m1 := strings.EqualFold(p1, oppHint) || (s1 != "" && strings.EqualFold(s1, oppHint))
				if m0 && !m1 {
					return 0
				}
				if m1 && !m0 {
					return 1
				}
			}
		}
	}

	// 2. Match rf.Players against known local player names / streaming aliases.
	if len(rf.Players) >= 2 {
		p0 := strings.TrimSpace(rf.Players[0])
		p1 := strings.TrimSpace(rf.Players[1])
		for _, raw := range localNames {
			alias := strings.TrimSpace(raw)
			if alias == "" {
				continue
			}
			m0 := strings.EqualFold(p0, alias)
			m1 := strings.EqualFold(p1, alias)
			if m0 && !m1 {
				return 1
			}
			if m1 && !m0 {
				return 0
			}
		}
	}

	// 3. Fall back to MsgStart bottom-seat perspective (opponent is 1 - bottom).
	for _, p := range rf.Packets {
		if p.Type != MsgStart {
			continue
		}
		if bottom, _, ok := replayStart(p.Data); ok {
			return 1 - bottom
		}
		break
	}
	return 1
}
