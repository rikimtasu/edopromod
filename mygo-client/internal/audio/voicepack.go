package audio

import (
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Voice event hook identifiers for modular voicepacks.
const (
	VoiceSummon       = "summon"
	VoiceSpSummon     = "spsummon"
	VoiceAttack       = "attack"
	VoiceDirectAttack = "direct_attack"
	VoiceActivate     = "activate"
	VoiceChain        = "chain"
	VoiceDamage       = "damage"
	VoiceWin          = "win"
	VoiceLose         = "lose"
	VoiceDraw         = "draw"
	VoiceTurnStart    = "turn_start"
)

// VoicePack describes a modular audio voicepack discovered under sound/voices/<name>/ or mods/<mod>/sound/voices/<name>/.
type VoicePack struct {
	ID        string
	Name      string
	Dir       string
	Events    map[string][]string // event key -> audio file paths
	CardLines map[uint32][]string // card passcode -> audio file paths
	LineCount int
}

// DiscoverVoicePacks scans <root>/sound/voices/* and <root>/mods/*/sound/voices/* (plus <root>/mods/*/voices/*).
func DiscoverVoicePacks(root string) []VoicePack {
	var searchRoots []string
	searchRoots = append(searchRoots, filepath.Join(root, "sound", "voices"))
	if modEntries, err := os.ReadDir(filepath.Join(root, "mods")); err == nil {
		for _, m := range modEntries {
			if !m.IsDir() || strings.HasPrefix(m.Name(), ".") {
				continue
			}
			searchRoots = append(searchRoots,
				filepath.Join(root, "mods", m.Name(), "sound", "voices"),
				filepath.Join(root, "mods", m.Name(), "voices"),
			)
		}
	}

	seen := map[string]bool{}
	var out []VoicePack
	for _, sr := range searchRoots {
		entries, err := os.ReadDir(sr)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if !ent.IsDir() || strings.HasPrefix(ent.Name(), ".") {
				continue
			}
			id := strings.ToLower(ent.Name())
			if seen[id] {
				continue
			}
			dir := filepath.Join(sr, ent.Name())
			vp := scanVoicePackDir(ent.Name(), dir)
			if vp.LineCount > 0 {
				seen[id] = true
				out = append(out, vp)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func scanVoicePackDir(name, dir string) VoicePack {
	vp := VoicePack{
		ID:        strings.ToLower(name),
		Name:      name,
		Dir:       dir,
		Events:    make(map[string][]string),
		CardLines: make(map[uint32][]string),
	}
	addFile := func(fullPath, relName string) {
		ext := strings.ToLower(filepath.Ext(relName))
		if !IsSupportedAudioExt(ext) {
			return
		}
		base := strings.ToLower(strings.TrimSuffix(filepath.Base(relName), ext))
		// Check passcode-named voice line (e.g. "89631139.ogg" or "89631139_1.ogg")
		prefix := base
		if idx := strings.IndexAny(base, "_- "); idx > 0 {
			prefix = base[:idx]
		}
		if code, err := strconv.ParseUint(prefix, 10, 32); err == nil && code >= 1000 {
			vp.CardLines[uint32(code)] = append(vp.CardLines[uint32(code)], fullPath)
			vp.LineCount++
			return
		}
		// Match event name by prefix (e.g. "summon.ogg", "summon_01.wav", "attack2.mp3")
		ev := normalizeVoiceEventKey(base)
		if ev != "" {
			vp.Events[ev] = append(vp.Events[ev], fullPath)
			vp.LineCount++
		}
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return vp
	}
	for _, ent := range entries {
		full := filepath.Join(dir, ent.Name())
		if ent.IsDir() {
			// Support nested folders like cards/89631139.ogg or summon/01.ogg
			subEv := normalizeVoiceEventKey(strings.ToLower(ent.Name()))
			subEntries, _ := os.ReadDir(full)
			for _, sub := range subEntries {
				if sub.IsDir() {
					continue
				}
				subFull := filepath.Join(full, sub.Name())
				ext := strings.ToLower(filepath.Ext(sub.Name()))
				if !IsSupportedAudioExt(ext) {
					continue
				}
				if subEv != "" {
					vp.Events[subEv] = append(vp.Events[subEv], subFull)
					vp.LineCount++
				} else {
					addFile(subFull, sub.Name())
				}
			}
			continue
		}
		addFile(full, ent.Name())
	}
	return vp
}

func normalizeVoiceEventKey(base string) string {
	for _, ev := range []string{
		VoiceDirectAttack, VoiceSpSummon, VoiceTurnStart,
		VoiceSummon, VoiceAttack, VoiceActivate, VoiceChain,
		VoiceDamage, VoiceWin, VoiceLose, VoiceDraw,
	} {
		if base == ev || strings.HasPrefix(base, ev+"_") || strings.HasPrefix(base, ev+"-") {
			return ev
		}
	}
	return ""
}

// ListVoicePacks returns all discovered modular voicepacks.
func (e *Engine) ListVoicePacks() []VoicePack {
	if e == nil {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]VoicePack, len(e.voicePacks))
	copy(out, e.voicePacks)
	return out
}

// ActiveVoicePack returns the currently selected voicepack ID ("" = disabled).
func (e *Engine) ActiveVoicePack() string {
	if e == nil {
		return ""
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.custom.VoicePack
}

// SetVoicePack selects and persists the active modular voicepack ("" disables voice lines).
func (e *Engine) SetVoicePack(id string) error {
	if e == nil {
		return nil
	}
	e.mu.Lock()
	e.custom.VoicePack = strings.ToLower(strings.TrimSpace(id))
	cfg := e.custom.Clone()
	e.mu.Unlock()
	return saveCustomConfig(e.root, cfg)
}

// PlayVoiceEvent triggers a card-specific or event-specific voice line from the active voicepack,
// respecting a short anti-overlap cooldown so rapid chain links don't stack voices.
func (e *Engine) PlayVoiceEvent(event string, cardCode uint32) bool {
	if e == nil {
		return false
	}
	e.mu.Lock()
	if !e.enableSound || e.muted || e.closed || e.custom.VoicePack == "" {
		e.mu.Unlock()
		return false
	}
	now := time.Now()
	if !e.lastVoiceAt.IsZero() && now.Sub(e.lastVoiceAt) < 900*time.Millisecond && event != VoiceWin && event != VoiceLose {
		e.mu.Unlock()
		return false
	}
	var active *VoicePack
	for i := range e.voicePacks {
		if strings.EqualFold(e.voicePacks[i].ID, e.custom.VoicePack) {
			active = &e.voicePacks[i]
			break
		}
	}
	if active == nil {
		e.mu.Unlock()
		return false
	}
	var pool []string
	if cardCode != 0 && len(active.CardLines[cardCode]) > 0 {
		pool = active.CardLines[cardCode]
	} else if len(active.Events[event]) > 0 {
		pool = active.Events[event]
	}
	if len(pool) == 0 {
		e.mu.Unlock()
		return false
	}
	chosen := pool[rand.Intn(len(pool))]
	e.lastVoiceAt = now
	samples, cached := e.sfxCache[chosen]
	if cached {
		if len(samples) > 0 {
			e.voices = append(e.voices, sfxVoice{samples: samples})
		}
		e.mu.Unlock()
		return true
	}
	if e.sfxLoading[chosen] {
		e.mu.Unlock()
		return true
	}
	e.sfxLoading[chosen] = true
	e.mu.Unlock()

	go func() {
		pcm, err := DecodeFile(chosen)
		e.mu.Lock()
		defer e.mu.Unlock()
		delete(e.sfxLoading, chosen)
		if err != nil || len(pcm) == 0 {
			return
		}
		e.sfxCache[chosen] = pcm
		if !e.closed && e.enableSound && !e.muted {
			e.voices = append(e.voices, sfxVoice{samples: pcm})
		}
	}()
	return true
}
