package data

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// CardRole classifies a Main Deck card into a competitive deckbuilding bucket
// for exact multivariate hypergeometric consistency analysis.
type CardRole string

const (
	RoleNone         CardRole = ""
	RoleStarter      CardRole = "starter"
	RoleExtender     CardRole = "extender"
	RoleHandtrap     CardRole = "handtrap"
	RoleBoardbreaker CardRole = "boardbreaker"
	RoleGarnet       CardRole = "garnet"
)

// AllCardRoles lists the assignable competitive roles in UI display order.
var AllCardRoles = []CardRole{
	RoleStarter,
	RoleExtender,
	RoleHandtrap,
	RoleBoardbreaker,
	RoleGarnet,
	RoleNone,
}

// NormalizeCardRole maps arbitrary strings to a valid CardRole.
func NormalizeCardRole(raw string) CardRole {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(RoleStarter):
		return RoleStarter
	case string(RoleExtender):
		return RoleExtender
	case string(RoleHandtrap):
		return RoleHandtrap
	case string(RoleBoardbreaker):
		return RoleBoardbreaker
	case string(RoleGarnet):
		return RoleGarnet
	default:
		return RoleNone
	}
}

// NextCardRole cycles a card's role tag in the Deck Studio Consistency modal.
func NextCardRole(r CardRole) CardRole {
	switch r {
	case RoleStarter:
		return RoleExtender
	case RoleExtender:
		return RoleHandtrap
	case RoleHandtrap:
		return RoleBoardbreaker
	case RoleBoardbreaker:
		return RoleGarnet
	case RoleGarnet:
		return RoleNone
	default:
		return RoleStarter
	}
}

// CardRoleLabel returns a concise human-readable label for a CardRole.
func CardRoleLabel(r CardRole) string {
	switch r {
	case RoleStarter:
		return "Starter"
	case RoleExtender:
		return "Extender"
	case RoleHandtrap:
		return "Handtrap"
	case RoleBoardbreaker:
		return "Breaker"
	case RoleGarnet:
		return "Garnet"
	default:
		return "Other"
	}
}

// CardRoleColorHex returns a flat semantic accent hex color for a CardRole.
func CardRoleColorHex(r CardRole) string {
	switch r {
	case RoleStarter:
		return "#3FA982"
	case RoleExtender:
		return "#5B9BD5"
	case RoleHandtrap:
		return "#E07A5F"
	case RoleBoardbreaker:
		return "#C586C0"
	case RoleGarnet:
		return "#E06666"
	default:
		return "#8E95A4"
	}
}

func encodeDefaultRole(r CardRole) uint32 {
	switch r {
	case RoleStarter:
		return 2
	case RoleExtender:
		return 3
	case RoleHandtrap:
		return 4
	case RoleBoardbreaker:
		return 5
	case RoleGarnet:
		return 6
	default:
		return 1 // RoleNone (initialized)
	}
}

func decodeDefaultRole(v uint32) (CardRole, bool) {
	switch v {
	case 0:
		return RoleNone, false
	case 1:
		return RoleNone, true
	case 2:
		return RoleStarter, true
	case 3:
		return RoleExtender, true
	case 4:
		return RoleHandtrap, true
	case 5:
		return RoleBoardbreaker, true
	case 6:
		return RoleGarnet, true
	default:
		return RoleNone, false
	}
}

// InferDefaultCardRole estimates a competitive role from PSCT analysis when the user
// has not explicitly overridden the card's role for a deck.
func InferDefaultCardRole(card *Card, db *CardDB) CardRole {
	if card == nil {
		return RoleNone
	}
	if role, ok := decodeDefaultRole(atomic.LoadUint32(&card.defaultRoleState)); ok {
		return role
	}
	if specialStarter(card) {
		atomic.StoreUint32(&card.defaultRoleState, encodeDefaultRole(RoleStarter))
		return RoleStarter
	}
	// Normal monsters in Main Deck are commonly engine bricks/garnets.
	if card.Type&TypeNormal != 0 && card.Type&TypePendulum == 0 {
		atomic.StoreUint32(&card.defaultRoleState, encodeDefaultRole(RoleGarnet))
		return RoleGarnet
	}
	an := AnalyzeCard(card, db)
	hasSearch := false
	hasSpecial := false
	hasGYSetup := false
	hasHandTrap := false
	hasBreaker := false
	for _, role := range an.Roles {
		switch role {
		case "Hand Trap":
			hasHandTrap = true
		case "Search":
			hasSearch = true
		case "GY Setup":
			hasGYSetup = true
		case "Special Summon":
			hasSpecial = true
		case "Removal", "Bounce", "Banish", "Negate":
			hasBreaker = true
		}
	}
	var out CardRole
	switch {
	case hasHandTrap:
		out = RoleHandtrap
	case hasSearch || hasGYSetup:
		out = RoleStarter
	case hasSpecial:
		out = RoleExtender
	case hasBreaker && (card.IsSpell() || card.IsTrap()):
		out = RoleBoardbreaker
	default:
		out = RoleNone
	}
	atomic.StoreUint32(&card.defaultRoleState, encodeDefaultRole(out))
	return out
}

// DeckRolesPath returns the JSON storage path under <root>/config/deck_roles.json.
func DeckRolesPath(root string) string {
	return filepath.Join(root, "config", "deck_roles.json")
}

type deckRolesCacheEntry struct {
	modTime time.Time
	size    int64
	exists  bool
	data    map[string]map[uint32]CardRole
}

var (
	deckRolesCacheMu sync.RWMutex
	deckRolesCache   = map[string]deckRolesCacheEntry{}
)

func cloneAllDeckRoles(src map[string]map[uint32]CardRole) map[string]map[uint32]CardRole {
	out := make(map[string]map[uint32]CardRole, len(src))
	for k, m := range src {
		cp := make(map[uint32]CardRole, len(m))
		for cid, role := range m {
			cp[cid] = role
		}
		out[k] = cp
	}
	return out
}

// LoadAllDeckRoles loads all saved per-deck card role overrides from disk (with stat-validated caching).
func LoadAllDeckRoles(root string) map[string]map[uint32]CardRole {
	path := DeckRolesPath(root)
	info, statErr := os.Stat(path)
	exists := statErr == nil
	var modTime time.Time
	var size int64
	if exists {
		modTime = info.ModTime()
		size = info.Size()
	}

	deckRolesCacheMu.RLock()
	if ent, ok := deckRolesCache[path]; ok && ent.exists == exists && (!exists || (ent.size == size && ent.modTime.Equal(modTime))) {
		cp := cloneAllDeckRoles(ent.data)
		deckRolesCacheMu.RUnlock()
		return cp
	}
	deckRolesCacheMu.RUnlock()

	if !exists || size == 0 {
		deckRolesCacheMu.Lock()
		deckRolesCache[path] = deckRolesCacheEntry{exists: exists, modTime: modTime, size: size, data: map[string]map[uint32]CardRole{}}
		deckRolesCacheMu.Unlock()
		return map[string]map[uint32]CardRole{}
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) == 0 {
		return map[string]map[uint32]CardRole{}
	}
	var all map[string]map[uint32]CardRole
	if err := json.Unmarshal(raw, &all); err != nil || all == nil {
		return map[string]map[uint32]CardRole{}
	}
	deckRolesCacheMu.Lock()
	deckRolesCache[path] = deckRolesCacheEntry{exists: true, modTime: modTime, size: size, data: cloneAllDeckRoles(all)}
	deckRolesCacheMu.Unlock()
	return all
}

// LoadDeckRoles returns the saved role overrides for a specific deck.
func LoadDeckRoles(root, deckName string) map[uint32]CardRole {
	key := strings.TrimSpace(deckName)
	all := LoadAllDeckRoles(root)
	if m, ok := all[key]; ok && m != nil {
		cp := make(map[uint32]CardRole, len(m))
		for k, v := range m {
			cp[k] = NormalizeCardRole(string(v))
		}
		return cp
	}
	return map[uint32]CardRole{}
}

// SaveDeckRoles persists role overrides for a single deck.
func SaveDeckRoles(root, deckName string, roles map[uint32]CardRole) error {
	key := strings.TrimSpace(deckName)
	if key == "" {
		return nil
	}
	all := LoadAllDeckRoles(root)
	clean := make(map[uint32]CardRole, len(roles))
	for cid, role := range roles {
		norm := NormalizeCardRole(string(role))
		clean[cid] = norm
	}
	all[key] = clean
	path := DeckRolesPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFileAtomic(path, raw, 0o644); err != nil {
		return err
	}
	deckRolesCacheMu.Lock()
	delete(deckRolesCache, path)
	deckRolesCacheMu.Unlock()
	return nil
}

// DeckRoleSummary aggregates copy counts across a Main Deck for the Deck Studio Ratio Strip.
type DeckRoleSummary struct {
	Total         int
	Starters      int
	Extenders     int
	Handtraps     int
	Boardbreakers int
	Garnets       int
	Other         int
}

// ComputeDeckRoleSummary counts effective roles (user override or inferred default) across Main Deck cards.
func ComputeDeckRoleSummary(d *Deck, db *CardDB, overrides map[uint32]CardRole) DeckRoleSummary {
	var sum DeckRoleSummary
	if d == nil {
		return sum
	}
	sum.Total = len(d.Main)
	for _, code := range d.Main {
		role, ok := overrides[code]
		if !ok && db != nil {
			role = InferDefaultCardRole(db.Cards[code], db)
		}
		switch role {
		case RoleStarter:
			sum.Starters++
		case RoleExtender:
			sum.Extenders++
		case RoleHandtrap:
			sum.Handtraps++
		case RoleBoardbreaker:
			sum.Boardbreakers++
		case RoleGarnet:
			sum.Garnets++
		default:
			sum.Other++
		}
	}
	return sum
}
