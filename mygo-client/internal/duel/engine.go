package duel

import (
	"edopromod/mygo-client/internal/data"
)

// CoreKind identifies the local Yu-Gi-Oh! simulation core DLL backing a duel (Fluorohydride/YGOPro).
type CoreKind string

const (
	CoreYGOPro CoreKind = "ygopro"
)

// ServerCore returns the simulation core profile for online duels (Fluorohydride/YGOPro).
func ServerCore(srvPro bool) CoreKind {
	return CoreYGOPro
}

func (k CoreKind) DBProfile() data.DBProfile {
	return data.DBProfileYGOPro
}

// NormalizeCoreKind canonicalizes any core selector to Fluorohydride/YGOPro.
func NormalizeCoreKind(kind CoreKind) CoreKind {
	return CoreYGOPro
}

const (
	OCG_DUEL_CREATION_SUCCESS = 0
	OCG_DUEL_STATUS_END       = 0
	OCG_DUEL_STATUS_AWAITING  = 1
	OCG_DUEL_STATUS_CONTINUE  = 2

	// DefaultBotQueryFlags is the standard MSG_UPDATE_DATA query bitmask.
	DefaultBotQueryFlags uint32 = 0xF81FFF
)

// RawPacket holds one framed [msgType, payload] duel message emitted by a core or server.
type RawPacket struct {
	Type uint8
	Data []byte
}

// DuelEngine abstracts the local Fluorohydride ygopro-core simulation engine.
type DuelEngine interface {
	AddDeck(team uint8, deck *data.Deck)
	Start()
	Process() int
	PopMessages() []RawPacket
	SetResponse(resp []byte)
	SetResponseInt(v int32)
	LoadScriptBytes(raw []byte, name string) bool
	SyncFromCore(st *DuelState)
	QueryLocationRaw(rawTeam uint8, loc uint32, flags uint32) []byte
	CompatMode() bool
	Close()
}
