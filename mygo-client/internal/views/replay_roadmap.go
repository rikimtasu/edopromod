package views

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	"edopromod/mygo-client/internal/duel"
	"edopromod/mygo-client/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var replayRoadmapCache struct {
	mu    sync.Mutex
	path  string
	turns []duel.ReplayTurnRoadmap
	err   string
}

func (a *App) getReplayRoadmap(path string) ([]duel.ReplayTurnRoadmap, string) {
	replayRoadmapCache.mu.Lock()
	if replayRoadmapCache.path == path {
		turns, errMsg := replayRoadmapCache.turns, replayRoadmapCache.err
		replayRoadmapCache.mu.Unlock()
		return turns, errMsg
	}
	replayRoadmapCache.mu.Unlock()

	rf, err := duel.LoadReplay(path)
	var turns []duel.ReplayTurnRoadmap
	var errMsg string
	if err != nil {
		errMsg = err.Error()
	} else if len(rf.Packets) == 0 {
		errMsg = "No packet stream in this replay (yrpX required for full combo roadmap)"
	} else {
		turns = duel.BuildReplayComboRoadmap(rf.Packets, a.GetDB())
		if len(turns) == 0 {
			errMsg = "No major summon or activation events found in this replay"
		}
	}

	replayRoadmapCache.mu.Lock()
	replayRoadmapCache.path = path
	replayRoadmapCache.turns = turns
	replayRoadmapCache.err = errMsg
	replayRoadmapCache.mu.Unlock()
	return turns, errMsg
}

func (a *App) renderReplayRoadmapPanel(padH float32) {
	ui.Dynamic(func() {
		if !a.ReplayRoadmapOpen.Get() {
			return
		}
		sel := a.SelectedReplay.Get()
		if sel == "" {
			return
		}
		turns, errMsg := a.getReplayRoadmap(sel)
		baseName := strings.TrimSuffix(filepath.Base(sel), filepath.Ext(sel))

		ui.Column().Style(
			s.Width(s.Fill),
			s.MaxHeight(260),
			s.Shrink(0),
			s.Background(theme.ColorSurface),
			s.BorderWidth(1, 0, 0, 0),
			s.BorderColor(theme.ColorAccent),
			s.Padding(theme.Sp2, padH),
			s.Gap(theme.Sp2),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(theme.Sp2)).Children(func() {
					ui.Text(a.Tf("replays.roadmap_title", baseName)).Style(s.FontSize(theme.TypeSM), s.FontWeight(s.Bold), s.TextColor(theme.ColorAccent))
					ui.Text(a.T("replays.roadmap_hint")).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
				})
				ui.Button(a.T("common.close")).Style(s.Padding(2, 8), s.FontSize(theme.TypeXS)).OnClick(func() {
					a.ReplayRoadmapOpen.Set(false)
				})
			})

			if errMsg != "" {
				ui.Text(errMsg).Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
				return
			}

			ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(theme.Sp2)).Children(func() {
					for _, tr := range turns {
						turn := tr
						ui.Column().Style(
							s.Width(s.Fill),
							s.Background(theme.ColorCanvas),
							s.BorderWidth(1),
							s.BorderColor(theme.ColorBorder),
							s.Radius(6),
							s.Padding(theme.Sp2),
							s.Gap(4),
						).Children(func() {
							ui.Text(a.Tf("replays.roadmap_turn", turn.Turn, turn.TurnPlayer+1, len(turn.Steps))).Style(
								s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(theme.ColorInk),
							)
							ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4)).Children(func() {
								for _, st := range turn.Steps {
									step := st
									tagColor := theme.ColorAccent
									switch step.Kind {
									case "spsummon", "summon":
										tagColor = theme.CatBlue
									case "activate":
										tagColor = theme.CatMauve
									case "damage":
										tagColor = theme.CatRed
									}
									lbl := step.CardName
									if lbl == "" && step.Amount > 0 {
										lbl = fmt.Sprintf("-%d LP", step.Amount)
									}
									if step.Kind != "" {
										lbl = fmt.Sprintf("[%s] %s", strings.ToUpper(step.Kind), lbl)
									}
									ui.Box().Style(
										s.Padding(2, 7),
										s.Radius(4),
										s.Background(theme.ColorSurface),
										s.BorderWidth(1),
										s.BorderColor(tagColor.Alpha(0.65)),
										s.Cursor(s.CursorPointer),
										s.Hover(s.BorderColor(tagColor)),
									).OnClick(func() {
										a.LaunchDuel(DuelLaunchConfig{
											Mode:          "replay",
											Title:         "Replay · " + baseName,
											ReplayPath:    sel,
											ReplaySeekPkt: step.PktIdx,
										})
									}).Children(func() {
										ui.Text(lbl).Style(s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(tagColor))
									})
								}
							})
						})
					}
				})
			})
		})
	})
}
