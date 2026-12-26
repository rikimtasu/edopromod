package duel

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	randv2 "math/rand/v2"
	"os"
	"slices"

	"edopromod/mygo-client/internal/data"
)

// Keep vanilla .yrpX packets unchanged. This is the host shuffle, independent
// of the core's RNG for dice, card effects and subsequent shuffles.
const shuffleSuffix = ".shuffle.json"
const shuffleAlgorithm = "go-rand-v2-chacha8-fisher-yates-v1"

type shuffledDeck struct {
	Seed     string   `json:"seed_hex"`
	Original []uint32 `json:"original"`
	Dealt    []uint32 `json:"top_first"`
}

type openingShuffle struct {
	Algorithm string          `json:"algorithm"`
	Replay    string          `json:"replay_sha256"`
	Teams     [2]shuffledDeck `json:"teams"` // raw core order, first player first
}

func shuffledMain(original []uint32, seed [32]byte) []uint32 {
	cards := slices.Clone(original)
	rng := randv2.New(randv2.NewChaCha8(seed))
	for i := len(cards) - 1; i > 0; i-- {
		j := rng.Uint64N(uint64(i + 1))
		cards[i], cards[j] = cards[j], cards[i]
	}
	return cards
}

func newOpeningShuffle(playerTeam uint8, player, bot *data.Deck) *openingShuffle {
	sh := &openingShuffle{Algorithm: shuffleAlgorithm}
	for i, deck := range []*data.Deck{player, bot} {
		var seed [32]byte
		rand.Read(seed[:])
		sh.Teams[i^int(playerTeam)] = shuffledDeck{
			Seed: hex.EncodeToString(seed[:]), Original: slices.Clone(deck.Main), Dealt: shuffledMain(deck.Main, seed),
		}
	}
	return sh
}

func writeReplay(path string, raw []byte, shuffle *openingShuffle) error {
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return err
	}
	if shuffle == nil {
		if err := os.Remove(path + shuffleSuffix); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	sh := *shuffle
	sh.Replay = fmt.Sprintf("%x", sha256.Sum256(raw))
	b, err := json.MarshalIndent(sh, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path+shuffleSuffix, b, 0o600)
}

// CheckOpeningShuffle checks reproducibility, not who chose the seeds. A
// missing companion means the replay contains no supported shuffle record.
func CheckOpeningShuffle(path string) error {
	f, err := os.Open(path + shuffleSuffix)
	if err != nil {
		return err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 128<<10))
	if err != nil {
		return err
	}
	var sh openingShuffle
	if json.Unmarshal(b, &sh) != nil || sh.Algorithm != shuffleAlgorithm {
		return fmt.Errorf("invalid or unsupported shuffle record")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if sh.Replay != fmt.Sprintf("%x", sha256.Sum256(raw)) {
		return fmt.Errorf("shuffle record does not match this replay")
	}
	rf, err := parseReplayBytes(path, raw)
	if err != nil {
		return err
	}
	for team, deck := range sh.Teams {
		seed, err := hex.DecodeString(deck.Seed)
		if err != nil || len(seed) != 32 || len(deck.Original) < 5 || !slices.Equal(shuffledMain(deck.Original, [32]byte(seed)), deck.Dealt) {
			return fmt.Errorf("player %d: deck order does not match seed", team+1)
		}
	}
	return sh.checkDraws(rf)
}

func (sh *openingShuffle) checkDraws(rf *ReplayFile) error {
	if len(rf.Packets) == 0 || rf.Packets[0].Type != MsgStart {
		return fmt.Errorf("missing opening packet")
	}
	var drawn [2]int
	for i, pkt := range rf.Packets {
		if pkt.Type == MsgNewTurn {
			break
		}
		if pkt.Type == MsgStart {
			if _, _, ok := replayStart(pkt.Data); !ok || i != 0 {
				return fmt.Errorf("invalid opening packet")
			}
			for team, deck := range sh.Teams {
				if int(binary.LittleEndian.Uint16(pkt.Data[len(pkt.Data)-8+4*team:])) != len(deck.Original) {
					return fmt.Errorf("player %d: deck size differs", team+1)
				}
			}
		}
		if pkt.Type != MsgDraw {
			continue
		}
		r := byteReader{b: pkt.Data}
		team := r.u8()
		n := r.seq(rf.IsCompatStream)
		width := 8
		if rf.IsCompatStream {
			width = 4
		}
		if team > 1 || n < 1 || n > 5-drawn[team] || r.rem() != n*width {
			return fmt.Errorf("invalid opening draw")
		}
		for range n {
			code := r.u32()
			if rf.IsCompatStream {
				code &= 0x7fffffff
			} else {
				r.u32() // position
			}
			if code == 0 || code != sh.Teams[team].Dealt[drawn[team]] {
				return fmt.Errorf("player %d: opening draw %d differs", team+1, drawn[team]+1)
			}
			drawn[team]++
		}
	}
	if drawn != [2]int{5, 5} {
		return fmt.Errorf("incomplete opening hands")
	}
	return nil
}
