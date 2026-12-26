//go:build windows

package duel

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"edopromod/mygo-client/internal/data"
)

// Use the actual core and card scripts. No fixture calls Duel.Win itself.
func TestNativeSpecialWins(t *testing.T) {
	root, _ := filepath.Abs(filepath.Join("..", "..", "..", "build", "gframe"))
	if _, err := os.Stat(filepath.Join(root, "ocgcore64.dll")); err != nil {
		t.Skip("native test runtime unavailable")
	}
	db, err := data.LoadCardDB(root)
	if err != nil {
		t.Fatal(err)
	}
	exodia := []uint32{33396948, 8124921, 44519536, 70903634, 7902349}
	duplicate := []uint32{33396948, 8124921, 44519536, 70903634, 70903634}
	ordinary := []uint32{89631139, 46986414, 89631139, 46986414, 89631139}
	deck := func(hand []uint32) *data.Deck {
		d := &data.Deck{Main: append([]uint32(nil), hand...)}
		for len(d.Main) < 40 {
			d.Main = append(d.Main, 46986414)
		}
		return d
	}
	check := func(t *testing.T, st *DuelState, winner, reason int, label string) {
		t.Helper()
		sum := ComputeMatchSummary(st, false)
		if st.Winner != winner || sum.Winner != winner || st.WinReason != reason || sum.WinReason != reason || st.LP != [2]int{8000, 8000} {
			t.Fatalf("winner=%d reason=%#x LP=%v, want %d/%#x; log=%v", st.Winner, st.WinReason, st.LP, winner, reason, st.Log)
		}
		if winner >= 0 && (st.ActivePrompt.Kind != PromptGameOver || !strings.Contains(sum.WinReasonText, label)) {
			t.Errorf("final prompt=%v reason=%q, want %q", st.ActivePrompt.Kind, sum.WinReasonText, label)
		}
	}
	for _, kind := range []CoreKind{CoreEDOPro, CoreYGOPro} {
		if kind == CoreYGOPro && FindYGOProCoreDLL(root) == "" {
			continue
		}
		profileDB := db
		if kind == CoreYGOPro {
			profileDB, err = data.LoadCardDBWithProfile(root, "English", data.DBProfileYGOPro)
			if err != nil {
				t.Fatal(err)
			}
		}
		t.Run(string(kind)+"/pot_of_greed", func(t *testing.T) {
			// Four pieces, Pot of Greed and the last piece on top. Exercise
			// the default and explicit EDOPro override with the same format.
			var override CoreKind
			if kind == CoreEDOPro {
				override = CoreEDOPro
			}
			d := deck([]uint32{33396948, 8124921, 44519536, 70903634, 55144522, 7902349})
			s, err := StartLocalSoloWithOptions(root, profileDB, nil, SoloOptions{Core: override, Format: "tcg", PlayerDeck: d, BotDeck: deck(ordinary), BotEngine: "builtin", NoShuffle: true, DisableAutoSave: true}, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if s.CoreKind != kind || s.State.CompatMode != (kind == CoreYGOPro) {
				t.Fatalf("core %q launched %s, want %s", override, s.CoreKind, kind)
			}
			activated := false
			for step := 0; step < 12 && s.State.Winner < 0; step++ {
				pr := s.State.ActivePrompt
				if pr.Kind == PromptIdleCmd {
					if activated {
						t.Fatalf("returned to idle, log=%v", s.State.Log)
					}
					for _, a := range pr.Actions {
						if a.Category == 5 && a.Code == 55144522 {
							s.SendInt(int32(a.Index<<16 | 5))
							activated = true
							break
						}
					}
					if !activated {
						t.Fatalf("no Pot of Greed: %+v log=%v", pr, s.State.Log)
					}
				} else if pr.Kind != PromptNone {
					s.SendBytes(computeBotResponse(s.State, step))
				} else {
					break
				}
			}
			check(t, s.State, 0, winExodia, "Exodia")
		})
		for _, tc := range []struct {
			name, order  string
			local, other []uint32
			winner       int
		}{
			{"opening_first", "first", exodia, ordinary, 0},
			{"opening_second", "second", exodia, ordinary, 0},
			{"opponent", "first", ordinary, exodia, 1},
			{"both", "first", exodia, exodia, 2},
			{"both_second", "second", exodia, exodia, 2},
			{"duplicate_limb", "first", duplicate, ordinary, -1},
		} {
			t.Run(string(kind)+"/"+tc.name, func(t *testing.T) {
				s, err := StartLocalSoloWithOptions(root, profileDB, nil, SoloOptions{Core: kind, PlayerDeck: deck(tc.local), BotDeck: deck(tc.other), BotEngine: "builtin", GoFirstMode: tc.order, NoShuffle: true, DualControl: true, DisableAutoSave: true}, nil)
				if err != nil {
					t.Fatal(err)
				}
				defer s.Close()
				if tc.winner < 0 {
					check(t, s.State, -1, 0, "")
					if s.State.ActivePrompt.Kind != PromptIdleCmd {
						t.Errorf("expected play to continue, got %v", s.State.ActivePrompt.Kind)
					}
					return
				}
				check(t, s.State, tc.winner, 0x10, "Exodia")
				if !s.HasReplay() || s.LastSavedReplayPath != "" || len(s.State.Hand[0]) != 5 || len(s.State.Hand[1]) != 5 {
					t.Fatalf("opening result: replay %v, path %q, hands %d/%d", s.HasReplay(), s.LastSavedReplayPath, len(s.State.Hand[0]), len(s.State.Hand[1]))
				}
				p := filepath.Join(t.TempDir(), "opening.yrpX")
				if err := SaveYRPX(p, "A", "B", s.Recorded); err != nil {
					t.Fatal(err)
				}
				rf, err := LoadReplay(p)
				if err != nil {
					t.Fatal(err)
				}
				play := &Session{Mode: "replay", ReplayFile: rf, State: rf.newState(profileDB, "opening", "A", "B")}
				for play.ReplayIdx < len(rf.Packets) {
					play.applyNextReplayPacket()
				}
				check(t, play.State, tc.winner, 0x10, "Exodia")
			})
		}
	}
	for _, tc := range []struct {
		name, zone     string
		cards          []uint32
		winner, reason int
		label          string
	}{
		{"true_exodia", "MZONE", []uint32{37984331, 8124921, 44519536, 70903634, 7902349}, 1, 0x21, "True Exodia"},
		{"destiny_board", "SZONE", []uint32{94212438, 31893528, 67287533, 94772232, 30170981}, 0, 0x15, "Destiny Board"},
		{"fifth_piece_drawn", "HAND", exodia[:4], 0, 0x10, "Exodia"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var script strings.Builder
			script.WriteString("Debug.ReloadFieldBegin(DUEL_MODE_MR5)\nDebug.SetPlayerInfo(0,8000,0,0)\nDebug.SetPlayerInfo(1,8000,0,0)\n")
			for i, c := range tc.cards {
				fmt.Fprintf(&script, "Debug.AddCard(%d,0,0,LOCATION_%s,%d,POS_FACEUP_ATTACK)\n", c, tc.zone, i)
			}
			script.WriteString("Debug.AddCard(7902349,0,0,LOCATION_DECK,0,POS_FACEDOWN_DEFENSE)\nDebug.ReloadFieldEnd()\n")
			if tc.zone == "HAND" {
				script.WriteString(`local e=Effect.GlobalEffect()
e:SetType(EFFECT_TYPE_FIELD+EFFECT_TYPE_CONTINUOUS)
e:SetCode(EVENT_PREDRAW)
e:SetOperation(function(e) e:Reset() Duel.Draw(0,1,REASON_EFFECT) end)
Duel.RegisterEffect(e,0)`)
			}
			path := filepath.Join(t.TempDir(), tc.name+".lua")
			if err := os.WriteFile(path, []byte(script.String()), 0600); err != nil {
				t.Fatal(err)
			}
			s, err := StartPuzzle(root, db, "Player", data.PuzzleEntry{Path: path}, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			check(t, s.State, tc.winner, tc.reason, tc.label)
		})
	}
}
