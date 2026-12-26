package duel

import (
	"strings"

	"edopromod/mygo-client/internal/data"
)

// CoreKind identifies which local Yu-Gi-Oh! simulation core DLL backs a duel.
type CoreKind string

const (
	CoreEDOPro CoreKind = "edopro"
	CoreYGOPro CoreKind = "ygopro"
)

// Online games run on the server. The client needs the matching data and
// protocol profile regardless of the engine selected for local play.
func ServerCore(srvPro bool) CoreKind {
	if srvPro {
		return CoreYGOPro
	}
	return CoreEDOPro
}

func (k CoreKind) DBProfile() data.DBProfile {
	if NormalizeCoreKind(k) == CoreYGOPro {
		return data.DBProfileYGOPro
	}
	return data.DBProfileEDOPro
}

// NormalizeCoreKind defaults local duels to Fluorohydride in every format.
func NormalizeCoreKind(kind CoreKind) CoreKind {
	switch strings.ToLower(strings.TrimSpace(string(kind))) {
	case "edopro", "ignis", "ocgcore64":
		return CoreEDOPro
	default:
		return CoreYGOPro
	}
}

const (
	OCG_DUEL_CREATION_SUCCESS = 0
	OCG_DUEL_STATUS_END       = 0
	OCG_DUEL_STATUS_AWAITING  = 1
	OCG_DUEL_STATUS_CONTINUE  = 2

	// DefaultBotQueryFlags matches EDOPro's standard MSG_UPDATE_DATA query bitmask.
	DefaultBotQueryFlags uint32 = 0xF81FFF
)

// RawPacket holds one framed [msgType, payload] duel message emitted by a core or server.
type RawPacket struct {
	Type uint8
	Data []byte
}

// DuelEngine abstracts a local Yu-Gi-Oh! simulation core (e.g. EDOPro ocgcore64.dll
// or Fluorohydride ygopro-core DLL) so Session can drive either core uniformly.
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
