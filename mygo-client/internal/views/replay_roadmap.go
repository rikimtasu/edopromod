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
	audit duel.ReplayAuditReport
	err   string
}

var replayRoadmapTab = ui.NewSignal(0) // 0=Roadmap, 1=Handtrap Audit, 2=Card Flows

func (a *App) getReplayRoadmap(path string) ([]duel.ReplayTurnRoadmap, duel.ReplayAuditReport, string) {
	replayRoadmapCache.mu.Lock()
	if replayRoadmapCache.path == path {
		turns, audit, errMsg := replayRoadmapCache.turns, replayRoadmapCache.audit, replayRoadmapCache.err
		replayRoadmapCache.mu.Unlock()
		return turns, audit, errMsg
	}
	replayRoadmapCache.mu.Unlock()

	rf, err := duel.LoadReplay(path)
	var turns []duel.ReplayTurnRoadmap
	var audit duel.ReplayAuditReport
	var errMsg string
	if err != nil {
		errMsg = err.Error()
	} else {
		if simErr := rf.EnsureSimulatedPackets(a.Root, a.GetDB()); simErr != nil {
			errMsg = simErr.Error()
		} else if len(rf.Packets) == 0 {
			errMsg = "No packet stream in this replay"
		} else {
			db := a.GetDB()
			turns = duel.BuildReplayComboRoadmap(rf.Packets, db)
			audit = duel.BuildReplayAuditReport(rf, db)
			if len(turns) == 0 && len(audit.Hits) == 0 && len(audit.Flows) == 0 {
				errMsg = "No major summon or activation events found in this replay"
			}
		}
	}

	replayRoadmapCache.mu.Lock()
	replayRoadmapCache.path = path
	replayRoadmapCache.turns = turns
	replayRoadmapCache.audit = audit
	replayRoadmapCache.err = errMsg
	replayRoadmapCache.mu.Unlock()
	return turns, audit, errMsg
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
		turns, audit, errMsg := a.getReplayRoadmap(sel)
		baseName := strings.TrimSuffix(filepath.Base(sel), filepath.Ext(sel))
		activeTab := replayRoadmapTab.Get()

		ui.Column().Style(
			s.Width(s.Fill),
			s.MaxHeight(280),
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
					tabLabels := []struct {
						idx   int
						label string
					}{
						{0, fmt.Sprintf("Roadmap (%d)", len(turns))},
						{1, fmt.Sprintf("Handtraps (%d)", len(audit.Hits))},
						{2, fmt.Sprintf("Card Flows (%d)", len(audit.Flows))},
					}
					for _, tb := range tabLabels {
						idx := tb.idx
						isSel := activeTab == idx
						bg := theme.ColorCanvas
						fg := theme.InkMuted
						bd := theme.ColorBorder
						if isSel {
							bg = theme.ColorAccent.Alpha(0.18)
							fg = theme.ColorAccent
							bd = theme.ColorAccent
						}
						ui.Box().Style(
							s.Padding(2, 8),
							s.Radius(4),
							s.Background(bg),
							s.BorderWidth(1),
							s.BorderColor(bd),
							s.Cursor(s.CursorPointer),
						).OnClick(func() {
							replayRoadmapTab.Set(idx)
						}).Children(func() {
							ui.Text(tb.label).Style(s.FontSize(theme.TypeXS), s.FontWeight(s.Semibold), s.TextColor(fg))
						})
					}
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
					switch activeTab {
					case 1:
						if len(audit.Hits) == 0 {
							ui.Text("No meta handtrap choke points detected in this replay.").Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
							return
						}
						for _, h := range audit.Hits {
							hit := h
							accent := theme.CatRed
							statusTag := "EXPOSED"
							if hit.Dodged {
								accent = theme.CatGreen
								statusTag = "CHAIN-BLOCKED"
							} else if hit.Scope == "rest-of-turn" {
								accent = theme.CatPeach
								statusTag = "TURN-LOCK"
							}
							ui.Box().Style(
								s.Width(s.Fill),
								s.Background(theme.ColorCanvas),
								s.BorderWidth(1),
								s.BorderColor(accent.Alpha(0.55)),
								s.Radius(6),
								s.Padding(theme.Sp1, theme.Sp2),
								s.Cursor(s.CursorPointer),
								s.Hover(s.BorderColor(accent)),
							).OnClick(func() {
								a.LaunchDuel(DuelLaunchConfig{
									Mode:          "replay",
									Title:         "Replay · " + baseName,
									ReplayPath:    sel,
									ReplaySeekPkt: hit.PktIdx,
								})
							}).Children(func() {
								ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
									ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
										ui.Text(fmt.Sprintf("T%d · P%d · Step %d · %s", hit.Turn, hit.Player+1, hit.Step, hit.Name)).Style(
											s.FontSize(theme.TypeXS), s.FontWeight(s.Bold), s.TextColor(accent),
										)
										ui.Text(statusTag).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(accent))
									})
									detail := hit.Trigger
									if hit.Dodged && hit.DodgeNote != "" {
										detail += " · " + hit.DodgeNote
									}
									ui.Text(detail).Style(s.FontSize(10.5), s.TextColor(theme.ColorInk))
								})
							})
						}
					case 2:
						if len(audit.Flows) == 0 {
							ui.Text("No card-to-card flow edges attributed in this replay.").Style(s.FontSize(theme.TypeXS), s.TextColor(theme.InkMuted))
							return
						}
						ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(4)).Children(func() {
							for _, fl := range audit.Flows {
								flow := fl
								lbl := fmt.Sprintf("P%d %s → %s (%s→%s)", flow.Player+1, flow.SourceName, flow.TargetName, flow.FromLabel, flow.ToLabel)
								if flow.Count > 1 {
									lbl += fmt.Sprintf(" ×%d", flow.Count)
								}
								ui.Box().Style(
									s.Padding(3, 8),
									s.Radius(4),
									s.Background(theme.ColorCanvas),
									s.BorderWidth(1),
									s.BorderColor(theme.CatBlue.Alpha(0.55)),
								).Children(func() {
									ui.Text(lbl).Style(s.FontSize(10.5), s.TextColor(theme.ColorInk))
								})
							}
						})
					default:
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
					}
				})
			})
		})
	})
}
