// Package adapter runs the same tactical EDOPBot revision for both seats.
// compare.py builds it as edopbot/adapter in a temporary module.
package adapter

import (
	"context"
	"fmt"

	"edopbot/internal/botrunner"
	"edopbot/internal/protocol"
	"edopbot/internal/search"
	"edopbot/internal/state"
)

const dialect = protocol.DialectYGOPro

var Load = search.LoadCardLookup

type Bot struct {
	lookup *search.CardLookup
	engine *search.Engine
	board  *state.BoardState
	guard  *botrunner.IdleCycleDetector
	view   *search.LiveContext
}

func New(db *search.CardLookup, seat byte, main, extra []uint32, sizes [2]int) *Bot {
	b := state.NewBoardState()
	b.SelfPlayer = seat
	for i, n := range sizes {
		b.Players[i].LP = 8000
		b.Players[i].DeckCount = n
	}
	return &Bot{
		lookup: db, engine: search.NewEngine(nil, db, search.Config{}), board: b,
		guard: botrunner.NewIdleCycleDetector(),
		view:  &search.LiveContext{SelfMainDeck: main, SelfExtraDeck: extra},
	}
}

func (b *Bot) Observe(kind byte, body []byte) {
	if protocol.IsPromptMsgType(kind) {
		return
	}
	msg := protocol.RawMsg{Type: kind, Body: body}
	if v, ok := protocol.ViewerMessageWithDialect(msg, b.board.SelfPlayer, dialect); ok {
		b.board.ApplyMsgWithDialect(v, dialect)
		b.engine.BeliefTracker().ObserveProtocolMsg(v, dialect, b.board, b.board.SelfPlayer, b.lookup)
	}
}

func (b *Bot) Choose(ctx context.Context, raw string) ([]byte, error) {
	p, err := protocol.DecodePromptWithDialect(protocol.RawMsg{Type: raw[0], Body: []byte(raw[1:])}, dialect)
	if err != nil {
		return nil, err
	}
	if p.Player() != b.board.SelfPlayer {
		return nil, fmt.Errorf("prompt for wrong seat")
	}
	protocol.MaskSelection(p)
	r, err := b.engine.ChooseAction(ctx, b.board, p, nil, nil, b.view)
	if err != nil {
		return nil, err
	}
	resp := r.Response
	if idle, ok := p.(*protocol.SelectIdleCmdPrompt); ok {
		if alt, replace := b.guard.Check(b.board, idle, resp); replace {
			resp = alt
		}
	}
	// Like the sidecar, record the proposal before the client reviews it.
	if ch, ok := p.(*protocol.SelectChainPrompt); !ok || len(ch.Chains) > 0 {
		botrunner.RecordDecision(b.board, p, resp, b.lookup)
	}
	return protocol.TranslateResponseForDialect(p, resp, dialect), nil
}
