package duel

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
)

// Check a local replay collection without logging player names or changing
// the source files. Use the workspace core for any legacy seed-based files.
func TestReplayFolderPlayback(t *testing.T) {
	root := os.Getenv("REPLAY_AUDIT_ROOT")
	if root == "" {
		t.Skip("set REPLAY_AUDIT_ROOT to the game folder containing replay/")
	}
	workspace, err := filepath.Abs(filepath.Join("..", "..", "..", "build", "gframe"))
	if err != nil {
		t.Fatal(err)
	}
	db, err := data.LoadCardDB(workspace)
	if err != nil {
		t.Fatal(err)
	}
	hist := data.LoadMatchHistory(root)
	files := ListReplays(root)
	if len(files) == 0 {
		t.Fatal("no replays found")
	}
	for _, file := range files {
		t.Run(file.Format, func(t *testing.T) {
			// Drive the same playback paths manually, without the timer racing a seek.
			s, err := StartReplayWithDispatch(workspace, db, file.Path, nil, func(func()) {})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if s.ReplayFile.IsYRP1 || s.ReplayFile.IsYRP2 {
				counts := map[uint8]int{}
				for _, p := range s.ReplayFile.Packets {
					counts[p.Type]++
				}
				t.Logf("seed replay flags=%x responses=%d retry=%d end=%d", s.ReplayFile.DuelFlags, len(s.ReplayFile.Responses), counts[MsgRetry], s.ReplayFile.Packets[len(s.ReplayFile.Packets)-1].Type)
			}
			opening := s.State
			t.Logf("%d bytes: %d packets, classic=%v, LP=%v deck=%v extra=%v hands=%d/%d setupMissing=%v", file.Size, len(s.ReplayFile.Packets), opening.CompatMode, opening.LP, opening.DeckCount, opening.ExtraCount, len(opening.Hand[0]), len(opening.Hand[1]), opening.ReplayMissingSetup)
			total := len(s.ReplayFile.Packets)
			for s.ReplayIdx < total {
				s.ReplayStep()
			}
			end := s.State
			sum := ComputeMatchSummary(end, false)
			t.Logf("end LP=%v turn=%d winner=%d summons=%d chains=%d attacks=%d", end.LP, end.Turn, end.Winner, sum.Players[0].Summons+sum.Players[1].Summons, sum.Players[0].Chains+sum.Players[1].Chains, sum.Players[0].Attacks+sum.Players[1].Attacks)
			if end.Turn != s.ReplayFile.TurnCount {
				t.Errorf("turns: %d, expected %d", end.Turn, s.ReplayFile.TurnCount)
			}
			for _, h := range hist {
				if file.ModTime.Sub(h.Timestamp).Abs() > 15*time.Second {
					continue
				}
				if end.LP != [2]int{h.FinalLP0, h.FinalLP1} || (end.Winner == 0) != h.Won || sum.TotalTurns != h.Turns || sum.Players[0].FinalLP != h.FinalLP0 || sum.Players[1].FinalLP != h.FinalLP1 {
					t.Error("LP, turns or winner differ from nearby history entry")
				}
				if m := s.ReplayTurnMarkers(); len(m) > 0 && (m[0].Player == 0) != h.WentFirst {
					t.Error("wrong first turn marker")
				}
				break
			}
			s.ReplayRestart()
			s.ReplayJumpTo(total / 2)
			s.ReplayJumpTo(0)
			for s.ReplayIdx < total {
				s.ReplayStepTurn()
			}
			got := s.State
			for _, part := range []struct {
				name      string
				got, want any
			}{
				{"summary", ComputeMatchSummary(got, false), sum}, {"LP history", got.LPHistory, end.LPHistory}, {"monsters", got.MZone, end.MZone}, {"spell/traps", got.SZone, end.SZone}, {"hand", got.Hand, end.Hand},
			} {
				if !reflect.DeepEqual(part.got, part.want) {
					t.Errorf("restart and seeking changed %s", part.name)
				}
			}
		})
	}
}
