package duel

import (
	"encoding/binary"
	"os"
	"testing"

	"edopromod/mygo-client/internal/data"
)

func TestSaveReplayShuffleLifecycle(t *testing.T) {
	for _, compat := range []bool{false, true} {
		player := &data.Deck{Main: []uint32{1, 1, 2, 3, 4, 5}}
		bot := &data.Deck{Main: []uint32{6, 7, 8, 9, 10, 11, 12}}
		sh := newOpeningShuffle(1, player, bot)
		player.Main[0] = 99
		if sh.Teams[1].Original[0] != 1 || sh.Teams[0].Seed == sh.Teams[1].Seed {
			t.Fatal("expected independent seeds and immutable deck snapshots")
		}
		s := &Session{Root: t.TempDir(), Mode: "solo", State: NewDuelState(nil, "", "", "", 8000), openingShuffle: sh}
		s.Recorded = []RawPacket{{Type: MsgStart, Data: startPayload(1, compat, 0, 8000, 7, 0, 6, 0)}}
		for team, d := range sh.Teams {
			draw := []byte{byte(team), 5}
			if !compat {
				draw = append(draw, 0, 0, 0)
			}
			for _, id := range d.Dealt[:5] {
				draw = binary.LittleEndian.AppendUint32(draw, id)
				if !compat {
					draw = binary.LittleEndian.AppendUint32(draw, 0)
				}
			}
			s.Recorded = append(s.Recorded, RawPacket{Type: MsgDraw, Data: draw})
		}
		s.Recorded = append(s.Recorded, RawPacket{Type: MsgNewTurn, Data: []byte{0}})
		save := func(name string) string {
			t.Helper()
			path, err := s.SaveReplay(name)
			if err != nil {
				t.Fatal(err)
			}
			return path
		}
		if err := CheckOpeningShuffle(save("live")); !os.IsNotExist(err) {
			t.Fatalf("disclosed live deal: %v", err)
		}
		s.State.Winner = 0
		path, err := RenameReplay(save("finished"), "renamed")
		if err != nil {
			t.Fatal(err)
		}
		if err := CheckOpeningShuffle(path); err != nil {
			t.Fatal(err)
		}
		seed := sh.Teams[0].Seed
		sh.Teams[0].Seed = "00"
		if CheckOpeningShuffle(save("wrong-seed")) == nil {
			t.Fatal("accepted invalid seed")
		}
		sh.Teams[0].Seed = seed
		sh.Teams[0].Dealt[6] = 100
		if CheckOpeningShuffle(save("tail")) == nil {
			t.Fatal("accepted changed undrawn card")
		}
		if err := DeleteReplay(path); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(path + shuffleSuffix); !os.IsNotExist(err) {
			t.Fatal("orphaned shuffle record")
		}
		s.openingShuffle = nil
		if err := CheckOpeningShuffle(save("tail")); !os.IsNotExist(err) {
			t.Fatal("stale shuffle record after overwrite")
		}
	}
}
