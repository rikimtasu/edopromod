package data

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"sort"
	"sync"
	"time"
)

const (
	DefaultOBSOverlayPort = 47321
	obsLoopbackHost       = "127.0.0.1"
	obsOverlayScheme      = "http"
)

// OBSRecentMatch is a compact JSON summary of a recent completed duel for the OBS overlay.
type OBSRecentMatch struct {
	DeckName          string    `json:"deck_name"`
	Opponent          string    `json:"opponent"`
	OpponentArchetype string    `json:"opponent_archetype"`
	Won               bool      `json:"won"`
	WentFirst         bool      `json:"went_first"`
	CoinKnown         bool      `json:"coin_known"`
	WonCoin           bool      `json:"won_coin"`
	Turns             int       `json:"turns"`
	Timestamp         time.Time `json:"timestamp"`
}

// OBSLiveDuel carries real-time duel scoreboard fields for the /live OBS Browser Source.
type OBSLiveDuel struct {
	PlayerName        string   `json:"player_name"`
	OpponentName      string   `json:"opponent_name"`
	OpponentArchetype string   `json:"opponent_archetype"`
	LP0               int      `json:"lp0"`
	LP1               int      `json:"lp1"`
	Turn              int      `json:"turn"`
	TurnPlayer        int      `json:"turn_player"`
	Phase             string   `json:"phase"`
	ChainCount        int      `json:"chain_count"`
	ActiveLocks       []string `json:"active_locks,omitempty"`
	LastAction        string   `json:"last_action,omitempty"`
}

// OBSDeckCard is one grouped card entry for the /deck OBS Browser Source.
type OBSDeckCard struct {
	Code     uint32 `json:"code"`
	Name     string `json:"name"`
	Count    int    `json:"count"`
	Category string `json:"category"` // "monster", "spell", "trap", "extra"
}

// OBSDecklist holds the active deck breakdown for the /deck OBS Browser Source.
type OBSDecklist struct {
	Name       string        `json:"name"`
	MainCount  int           `json:"main_count"`
	ExtraCount int           `json:"extra_count"`
	SideCount  int           `json:"side_count"`
	Main       []OBSDeckCard `json:"main"`
	Extra      []OBSDeckCard `json:"extra"`
	Side       []OBSDeckCard `json:"side"`
}

// BuildOBSDecklist groups a Deck's Main, Extra, and Side cards for the /deck OBS overlay.
func BuildOBSDecklist(deck *Deck, db *CardDB) *OBSDecklist {
	if deck == nil {
		return nil
	}
	groupCards := func(codes []uint32, forceExtra bool) []OBSDeckCard {
		counts := map[uint32]int{}
		for _, c := range codes {
			if c != 0 {
				counts[c]++
			}
		}
		out := make([]OBSDeckCard, 0, len(counts))
		for code, cnt := range counts {
			name := fmt.Sprintf("#%d", code)
			cat := "monster"
			if forceExtra {
				cat = "extra"
			}
			if db != nil {
				if card := db.Cards[code]; card != nil {
					if card.Name != "" {
						name = card.Name
					}
					if !forceExtra {
						switch {
						case card.IsSpell():
							cat = "spell"
						case card.IsTrap():
							cat = "trap"
						default:
							cat = "monster"
						}
					}
				}
			}
			out = append(out, OBSDeckCard{Code: code, Name: name, Count: cnt, Category: cat})
		}
		catOrder := map[string]int{"monster": 0, "spell": 1, "trap": 2, "extra": 3}
		sort.Slice(out, func(i, j int) bool {
			if catOrder[out[i].Category] != catOrder[out[j].Category] {
				return catOrder[out[i].Category] < catOrder[out[j].Category]
			}
			if out[i].Count != out[j].Count {
				return out[i].Count > out[j].Count
			}
			return out[i].Name < out[j].Name
		})
		return out
	}
	return &OBSDecklist{
		Name:       deck.Name,
		MainCount:  len(deck.Main),
		ExtraCount: len(deck.Extra),
		SideCount:  len(deck.Side),
		Main:       groupCards(deck.Main, false),
		Extra:      groupCards(deck.Extra, true),
		Side:       groupCards(deck.Side, false),
	}
}

// OBSOverlaySnapshot is the JSON payload served at GET /api/stats.
type OBSOverlaySnapshot struct {
	SessionStartedAt      time.Time             `json:"session_started_at"`
	ActiveDeck            string                `json:"active_deck"`
	InDuel                bool                  `json:"in_duel"`
	LiveOpponent          string                `json:"live_opponent"`
	LiveOpponentArchetype string                `json:"live_opponent_archetype"`
	LiveDuel              *OBSLiveDuel          `json:"live_duel,omitempty"`
	Decklist              *OBSDecklist          `json:"decklist,omitempty"`
	Session               OverallMatchStats     `json:"session"`
	Overall               OverallMatchStats     `json:"overall"`
	TopArchetypes         []ArchetypeMatchStats `json:"top_archetypes"`
	RecentMatches         []OBSRecentMatch      `json:"recent_matches"`
}

// BuildOBSSnapshot constructs a JSON-ready OBSOverlaySnapshot from match history and live state.
func BuildOBSSnapshot(records []MatchRecord, sessionStart time.Time, activeDeck string, inDuel bool, liveOpp, liveOppArch string) OBSOverlaySnapshot {
	sessionRecs := FilterMatchRecordsSince(records, sessionStart)
	sessionStats, _ := ComputeMatchStats(sessionRecs)
	overallStats, _ := ComputeMatchStats(records)
	archStats := ComputeArchetypeStats(records, "")
	if len(archStats) > 5 {
		archStats = archStats[:5]
	}

	limit := len(records)
	if limit > 5 {
		limit = 5
	}
	recent := make([]OBSRecentMatch, 0, limit)
	for i := 0; i < limit; i++ {
		r := records[i]
		arch := r.OpponentArchetype
		if arch == "" {
			arch = "Unknown"
		}
		recent = append(recent, OBSRecentMatch{
			DeckName:          r.DeckName,
			Opponent:          r.Opponent,
			OpponentArchetype: arch,
			Won:               r.Won,
			WentFirst:         r.WentFirst,
			CoinKnown:         r.CoinKnown,
			WonCoin:           r.WonCoin,
			Turns:             r.Turns,
			Timestamp:         r.Timestamp,
		})
	}

	return OBSOverlaySnapshot{
		SessionStartedAt:      sessionStart,
		ActiveDeck:            activeDeck,
		InDuel:                inDuel,
		LiveOpponent:          liveOpp,
		LiveOpponentArchetype: liveOppArch,
		Session:               sessionStats,
		Overall:               overallStats,
		TopArchetypes:         archStats,
		RecentMatches:         recent,
	}
}

// OBSOverlayServer serves a local-only (loopback) transparent HTML/CSS/JS Browser Source
// and JSON stats endpoint for OBS Studio and streaming setups.
type OBSOverlayServer struct {
	lifeMu   sync.Mutex
	mu       sync.Mutex
	provider func() OBSOverlaySnapshot
	srv      *http.Server
	ln       net.Listener
	port     int
	running  bool
}

// NewOBSOverlayServer creates a new loopback OBS overlay server backed by provider.
func NewOBSOverlayServer(provider func() OBSOverlaySnapshot) *OBSOverlayServer {
	return &OBSOverlayServer{
		provider: provider,
	}
}

// Handler returns the HTTP handler serving /api/stats and /overlay (also /).
func (s *OBSOverlayServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/stats", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		var snap OBSOverlaySnapshot
		if s.provider != nil {
			snap = s.provider()
		}
		_ = json.NewEncoder(w).Encode(snap)
	})
	serveOverlay := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(obsOverlayHTML))
	}
	mux.HandleFunc("/", serveOverlay)
	mux.HandleFunc("/overlay", serveOverlay)
	mux.HandleFunc("/live", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(obsLiveHTML))
	})
	mux.HandleFunc("/deck", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(obsDeckHTML))
	})
	return mux
}

// Start binds strictly to loopback on the given port and starts serving.
// If already running on the same port, Start is a no-op.
func (s *OBSOverlayServer) Start(port int) error {
	if port < 1024 || port > 65535 {
		port = DefaultOBSOverlayPort
	}
	s.lifeMu.Lock()
	defer s.lifeMu.Unlock()

	s.mu.Lock()
	if s.running && s.port == port {
		s.mu.Unlock()
		return nil
	}
	prevSrv := s.srv
	s.srv = nil
	s.ln = nil
	s.running = false
	s.mu.Unlock()

	if prevSrv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		_ = prevSrv.Shutdown(ctx)
		cancel()
	}

	addr := fmt.Sprintf("%s:%d", obsLoopbackHost, port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 3 * time.Second,
	}

	s.mu.Lock()
	s.ln = ln
	s.srv = srv
	s.port = ln.Addr().(*net.TCPAddr).Port
	s.running = true
	s.mu.Unlock()

	go func() {
		_ = srv.Serve(ln)
		s.mu.Lock()
		if s.srv == srv {
			s.srv = nil
			s.ln = nil
			s.running = false
		}
		s.mu.Unlock()
	}()
	return nil
}

// Stop gracefully shuts down the local OBS overlay server if running.
func (s *OBSOverlayServer) Stop() error {
	s.lifeMu.Lock()
	defer s.lifeMu.Unlock()

	s.mu.Lock()
	srv := s.srv
	s.srv = nil
	s.ln = nil
	s.running = false
	s.mu.Unlock()

	if srv == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	return srv.Shutdown(ctx)
}

// Running reports whether the local OBS overlay server is currently listening.
func (s *OBSOverlayServer) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

// Port returns the active loopback port (or 0 if stopped).
func (s *OBSOverlayServer) Port() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.running {
		return 0
	}
	return s.port
}

// URL returns the local OBS Browser Source address for the session stats bar (/overlay).
func (s *OBSOverlayServer) URL() string {
	return s.routeURL("/overlay")
}

// LiveURL returns the local OBS Browser Source address for the live duel scoreboard (/live).
func (s *OBSOverlayServer) LiveURL() string {
	return s.routeURL("/live")
}

// DeckURL returns the local OBS Browser Source address for the live decklist panel (/deck).
func (s *OBSOverlayServer) DeckURL() string {
	return s.routeURL("/deck")
}

func (s *OBSOverlayServer) routeURL(path string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.port
	if p == 0 {
		p = DefaultOBSOverlayPort
	}
	return fmt.Sprintf("%s://%s:%d%s", obsOverlayScheme, obsLoopbackHost, p, path)
}

const obsOverlayHTML = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>MyGO OBS Session Overlay</title>
<style>
  html, body {
    margin: 0;
    padding: 0;
    background: transparent !important;
    overflow: hidden;
    font-family: "Segoe UI", system-ui, -apple-system, sans-serif;
    color: #f3f6fb;
    -webkit-font-smoothing: antialiased;
  }
  .bar {
    display: inline-flex;
    align-items: center;
    gap: 14px;
    padding: 10px 16px;
    margin: 8px;
    border-radius: 12px;
    background: rgba(13, 18, 26, 0.88);
    border: 1px solid rgba(114, 168, 232, 0.35);
    box-shadow: 0 8px 24px rgba(0, 0, 0, 0.45);
    backdrop-filter: blur(8px);
  }
  .brand {
    display: flex;
    flex-direction: column;
    gap: 2px;
    padding-right: 12px;
    border-right: 1px solid rgba(255, 255, 255, 0.12);
    max-width: 210px;
  }
  .deck {
    font-size: 13px;
    font-weight: 700;
    color: #f8fafc;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .sub {
    font-size: 11px;
    color: #93a7c2;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .sub .arch {
    color: #67d4b4;
    font-weight: 600;
  }
  .stat {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    min-width: 56px;
  }
  .lbl {
    font-size: 10px;
    text-transform: uppercase;
    letter-spacing: 0.06em;
    color: #8fa3bf;
  }
  .val {
    font-size: 16px;
    font-weight: 800;
    line-height: 1.15;
    font-variant-numeric: tabular-nums;
  }
  .subval {
    font-size: 10px;
    color: #9bb0cb;
    font-variant-numeric: tabular-nums;
  }
  .win { color: #4ade80; }
  .loss { color: #f87171; }
  .accent { color: #60a5fa; }
  .gold { color: #fbbf24; }
  .recent {
    display: flex;
    align-items: center;
    gap: 5px;
    padding-left: 10px;
    border-left: 1px solid rgba(255, 255, 255, 0.12);
  }
  .dot {
    width: 20px;
    height: 20px;
    border-radius: 6px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    font-size: 11px;
    font-weight: 800;
  }
  .dot.w { background: rgba(74, 222, 128, 0.2); color: #4ade80; border: 1px solid rgba(74, 222, 128, 0.5); }
  .dot.l { background: rgba(248, 113, 113, 0.2); color: #f87171; border: 1px solid rgba(248, 113, 113, 0.5); }
  body.compact .recent, body.compact .split { display: none; }
</style>
</head>
<body>
  <div class="bar" id="bar">
    <div class="brand">
      <div class="deck" id="deck">MyGO Session</div>
      <div class="sub" id="sub">Waiting for duel...</div>
    </div>
    <div class="stat">
      <span class="lbl" id="modeLbl">Session</span>
      <span class="val accent" id="record">0W - 0L</span>
      <span class="subval" id="wr">0.0% WR</span>
    </div>
    <div class="stat split">
      <span class="lbl">1st / 2nd</span>
      <span class="val" id="order">0% / 0%</span>
      <span class="subval" id="orderSub">0G / 0G</span>
    </div>
    <div class="stat">
      <span class="lbl">Coin</span>
      <span class="val gold" id="coin">—</span>
      <span class="subval" id="coinSub">0 / 0</span>
    </div>
    <div class="stat">
      <span class="lbl">Streak</span>
      <span class="val" id="streak">—</span>
      <span class="subval" id="best">Best W0</span>
    </div>
    <div class="recent" id="recent"></div>
  </div>
<script>
(function() {
  const params = new URLSearchParams(window.location.search);
  const useOverall = params.get("mode") === "overall";
  if (params.get("compact") === "1") {
    document.body.classList.add("compact");
  }
  document.getElementById("modeLbl").textContent = useOverall ? "Overall" : "Session";

  function fmtPct(v) { return (v || 0).toFixed(0) + "%"; }

  async function refresh() {
    try {
      const res = await fetch("/api/stats", { cache: "no-store" });
      if (!res.ok) return;
      const data = await res.json();
      const st = useOverall ? (data.overall || {}) : (data.session || {});

      document.getElementById("deck").textContent = data.active_deck || "MyGO Client";
      const subEl = document.getElementById("sub");
      if (data.in_duel) {
        const arch = data.live_opponent_archetype && data.live_opponent_archetype !== "Unknown"
          ? data.live_opponent_archetype : (data.live_opponent || "Opponent");
        subEl.innerHTML = 'LIVE vs <span class="arch"></span>';
        subEl.querySelector(".arch").textContent = arch;
      } else if (data.recent_matches && data.recent_matches.length > 0) {
        const last = data.recent_matches[0];
        const arch = last.opponent_archetype && last.opponent_archetype !== "Unknown"
          ? last.opponent_archetype : last.opponent;
        subEl.innerHTML = 'Last: <span class="arch"></span>';
        subEl.querySelector(".arch").textContent = arch;
      } else {
        subEl.textContent = "Ready · Local OBS Overlay";
      }

      document.getElementById("record").textContent = (st.wins || 0) + "W - " + (st.losses || 0) + "L";
      document.getElementById("wr").textContent = (st.win_rate || 0).toFixed(1) + "% WR";
      document.getElementById("order").textContent = fmtPct(st.first_win_rate) + " / " + fmtPct(st.second_win_rate);
      document.getElementById("orderSub").textContent = (st.first_total || 0) + "G / " + (st.second_total || 0) + "G";

      if ((st.coin_total || 0) > 0) {
        document.getElementById("coin").textContent = fmtPct(st.coin_win_rate);
        document.getElementById("coinSub").textContent = (st.coin_wins || 0) + " / " + (st.coin_total || 0);
      } else {
        document.getElementById("coin").textContent = "—";
        document.getElementById("coinSub").textContent = "0 / 0";
      }

      const streakEl = document.getElementById("streak");
      const streak = st.streak || 0;
      streakEl.classList.remove("win", "loss");
      if (streak > 0) {
        streakEl.textContent = "W" + streak;
        streakEl.classList.add("win");
      } else if (streak < 0) {
        streakEl.textContent = "L" + (-streak);
        streakEl.classList.add("loss");
      } else {
        streakEl.textContent = "—";
      }
      document.getElementById("best").textContent = "Best W" + (st.best_streak || 0);

      const recEl = document.getElementById("recent");
      recEl.innerHTML = "";
      (data.recent_matches || []).slice(0, 5).forEach(function(m) {
        const d = document.createElement("span");
        d.className = "dot " + (m.won ? "w" : "l");
        d.textContent = m.won ? "W" : "L";
        d.title = (m.opponent_archetype || m.opponent || "") + (m.went_first ? " (1st)" : " (2nd)");
        recEl.appendChild(d);
      });
    } catch (_) {}
  }

  refresh();
  setInterval(refresh, 2000);
})();
</script>
</body>
</html>
`

const obsLiveHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>MyGO Live Match Overlay</title>
<style>
  * { box-sizing: border-box; margin: 0; padding: 0; }
  html, body {
    background: transparent !important;
    font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Noto Sans", sans-serif;
    color: #eef4fb;
    overflow: hidden;
  }
  .board {
    display: inline-flex;
    flex-direction: column;
    gap: 8px;
    padding: 12px 16px;
    min-width: 520px;
    background: rgba(11, 15, 23, 0.86);
    border: 1px solid rgba(96, 165, 250, 0.34);
    border-radius: 14px;
    box-shadow: 0 10px 28px rgba(0, 0, 0, 0.5);
    backdrop-filter: blur(10px);
  }
  .row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 14px;
  }
  .player {
    flex: 1;
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding: 6px 10px;
    border-radius: 10px;
    background: rgba(255, 255, 255, 0.04);
    border: 1px solid rgba(255, 255, 255, 0.08);
  }
  .player.active {
    border-color: rgba(251, 191, 36, 0.65);
    box-shadow: 0 0 14px rgba(251, 191, 36, 0.16);
  }
  .player.opp { text-align: right; }
  .pname {
    font-size: 13px;
    font-weight: 700;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .parch {
    font-size: 10px;
    font-weight: 700;
    color: #93c5fd;
    letter-spacing: 0.03em;
  }
  .lp {
    font-size: 24px;
    font-weight: 900;
    font-variant-numeric: tabular-nums;
    letter-spacing: -0.02em;
  }
  .lp.p0 { color: #4ade80; }
  .lp.p1 { color: #f87171; }
  .lpbar {
    height: 5px;
    border-radius: 999px;
    background: rgba(255, 255, 255, 0.1);
    overflow: hidden;
  }
  .lpfill {
    height: 100%;
    transition: width 0.35s ease;
  }
  .lpfill.p0 { background: linear-gradient(90deg, #22c55e, #4ade80); }
  .lpfill.p1 { background: linear-gradient(90deg, #ef4444, #f87171); margin-left: auto; }
  .center {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 4px;
    min-width: 96px;
  }
  .turn {
    font-size: 11px;
    font-weight: 800;
    letter-spacing: 0.08em;
    text-transform: uppercase;
    color: #fbbf24;
  }
  .phase {
    padding: 3px 9px;
    border-radius: 999px;
    font-size: 11px;
    font-weight: 800;
    background: rgba(96, 165, 250, 0.18);
    border: 1px solid rgba(96, 165, 250, 0.45);
    color: #bfdbfe;
  }
  .chain {
    display: none;
    padding: 2px 8px;
    border-radius: 999px;
    font-size: 10px;
    font-weight: 800;
    background: rgba(168, 85, 247, 0.25);
    border: 1px solid rgba(192, 132, 252, 0.6);
    color: #e9d5ff;
  }
  .meta {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    min-height: 18px;
    font-size: 11px;
    color: #9bb0cb;
  }
  .locks {
    display: flex;
    flex-wrap: wrap;
    gap: 5px;
  }
  .lock {
    padding: 2px 7px;
    border-radius: 999px;
    font-size: 10px;
    font-weight: 700;
    background: rgba(245, 158, 11, 0.2);
    border: 1px solid rgba(251, 191, 36, 0.55);
    color: #fde68a;
  }
  .action {
    margin-left: auto;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    max-width: 280px;
  }
  .idle {
    display: none;
    padding: 10px 16px;
    border-radius: 12px;
    background: rgba(11, 15, 23, 0.78);
    border: 1px solid rgba(255, 255, 255, 0.14);
    font-size: 12px;
    color: #9bb0cb;
  }
</style>
</head>
<body>
  <div class="board" id="board">
    <div class="row">
      <div class="player" id="p0Box">
        <div class="pname" id="p0Name">Player</div>
        <div class="parch" id="p0Deck">MyGO Client</div>
        <div class="lp p0" id="p0LP">8000</div>
        <div class="lpbar"><div class="lpfill p0" id="p0Bar" style="width:100%"></div></div>
      </div>
      <div class="center">
        <div class="turn" id="turn">TURN 1</div>
        <div class="phase" id="phase">MP1</div>
        <div class="chain" id="chain">CHAIN 1</div>
      </div>
      <div class="player opp" id="p1Box">
        <div class="pname" id="p1Name">Opponent</div>
        <div class="parch" id="p1Arch">Unknown</div>
        <div class="lp p1" id="p1LP">8000</div>
        <div class="lpbar"><div class="lpfill p1" id="p1Bar" style="width:100%"></div></div>
      </div>
    </div>
    <div class="meta">
      <div class="locks" id="locks"></div>
      <div class="action" id="action"></div>
    </div>
  </div>
  <div class="idle" id="idle">Waiting for live duel...</div>
<script>
(function() {
  const params = new URLSearchParams(window.location.search);
  const hideIdle = params.get("hide_idle") === "1";

  async function refresh() {
    try {
      const res = await fetch("/api/stats", { cache: "no-store" });
      if (!res.ok) return;
      const data = await res.json();
      const live = data.live_duel;
      const board = document.getElementById("board");
      const idle = document.getElementById("idle");

      if (!data.in_duel || !live) {
        board.style.display = "none";
        idle.style.display = hideIdle ? "none" : "inline-block";
        idle.textContent = (data.active_deck ? data.active_deck + " · " : "") + "Waiting for live duel...";
        return;
      }

      board.style.display = "inline-flex";
      idle.style.display = "none";

      document.getElementById("p0Name").textContent = live.player_name || "Player";
      document.getElementById("p0Deck").textContent = data.active_deck || "MyGO Client";
      document.getElementById("p1Name").textContent = live.opponent_name || data.live_opponent || "Opponent";
      document.getElementById("p1Arch").textContent = live.opponent_archetype || data.live_opponent_archetype || "Unknown";

      const lp0 = Math.max(0, live.lp0 || 0);
      const lp1 = Math.max(0, live.lp1 || 0);
      document.getElementById("p0LP").textContent = lp0;
      document.getElementById("p1LP").textContent = lp1;
      document.getElementById("p0Bar").style.width = Math.min(100, (lp0 / 8000) * 100) + "%";
      document.getElementById("p1Bar").style.width = Math.min(100, (lp1 / 8000) * 100) + "%";

      document.getElementById("p0Box").classList.toggle("active", (live.turn_player || 0) === 0);
      document.getElementById("p1Box").classList.toggle("active", (live.turn_player || 0) === 1);

      document.getElementById("turn").textContent = "TURN " + (live.turn || 1);
      document.getElementById("phase").textContent = live.phase || "DP";

      const chainEl = document.getElementById("chain");
      if ((live.chain_count || 0) > 0) {
        chainEl.style.display = "inline-block";
        chainEl.textContent = "CHAIN " + live.chain_count;
      } else {
        chainEl.style.display = "none";
      }

      const locksEl = document.getElementById("locks");
      locksEl.innerHTML = "";
      (live.active_locks || []).slice(0, 4).forEach(function(lk) {
        const sp = document.createElement("span");
        sp.className = "lock";
        sp.textContent = lk;
        locksEl.appendChild(sp);
      });

      document.getElementById("action").textContent = live.last_action || "";
    } catch (_) {}
  }

  refresh();
  setInterval(refresh, 1000);
})();
</script>
</body>
</html>
`

const obsDeckHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>MyGO Decklist Overlay</title>
<style>
  * { box-sizing: border-box; margin: 0; padding: 0; }
  html, body {
    background: transparent !important;
    font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Noto Sans", sans-serif;
    color: #eef4fb;
    overflow: hidden;
  }
  .panel {
    width: 310px;
    padding: 12px 14px;
    background: rgba(11, 15, 23, 0.86);
    border: 1px solid rgba(96, 165, 250, 0.32);
    border-radius: 14px;
    box-shadow: 0 10px 28px rgba(0, 0, 0, 0.5);
    backdrop-filter: blur(10px);
  }
  .hdr {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 8px;
    padding-bottom: 8px;
    margin-bottom: 8px;
    border-bottom: 1px solid rgba(255, 255, 255, 0.12);
  }
  .title {
    font-size: 14px;
    font-weight: 800;
    color: #f8fafc;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .counts {
    font-size: 10px;
    font-weight: 700;
    color: #93c5fd;
    white-space: nowrap;
  }
  .sec-lbl {
    font-size: 9px;
    font-weight: 800;
    letter-spacing: 0.08em;
    text-transform: uppercase;
    color: #94a3b8;
    margin: 7px 0 4px 0;
  }
  .list {
    display: flex;
    flex-direction: column;
    gap: 3px;
  }
  .card {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 3px 8px;
    border-radius: 6px;
    font-size: 11px;
    font-weight: 600;
    background: rgba(255, 255, 255, 0.05);
    border-left: 3px solid #60a5fa;
  }
  body.compact .card { padding: 2px 6px; font-size: 10px; }
  .card.monster { border-left-color: #f59e0b; }
  .card.spell { border-left-color: #10b981; }
  .card.trap { border-left-color: #ec4899; }
  .card.extra { border-left-color: #a855f7; }
  .cname {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .cnt {
    font-size: 10px;
    font-weight: 800;
    color: #fde68a;
    font-variant-numeric: tabular-nums;
    flex-shrink: 0;
  }
  .empty {
    font-size: 11px;
    color: #94a3b8;
  }
</style>
</head>
<body>
  <div class="panel">
    <div class="hdr">
      <div class="title" id="deckName">Active Deck</div>
      <div class="counts" id="deckCounts">0 / 0 / 0</div>
    </div>
    <div id="content"><div class="empty">No deck loaded.</div></div>
  </div>
<script>
(function() {
  const params = new URLSearchParams(window.location.search);
  const showSide = params.get("side") === "1";
  if (params.get("compact") === "1") {
    document.body.classList.add("compact");
  }

  function renderSection(title, items) {
    if (!items || items.length === 0) return "";
    let html = '<div class="sec-lbl">' + title + '</div><div class="list">';
    items.forEach(function(it) {
      const safeName = String(it.name || "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
      const cat = it.category || "monster";
      html += '<div class="card ' + cat + '"><span class="cname">' + safeName + '</span><span class="cnt">' + it.count + 'x</span></div>';
    });
    html += '</div>';
    return html;
  }

  async function refresh() {
    try {
      const res = await fetch("/api/stats", { cache: "no-store" });
      if (!res.ok) return;
      const data = await res.json();
      const dl = data.decklist;
      if (!dl) {
        document.getElementById("deckName").textContent = data.active_deck || "Active Deck";
        document.getElementById("deckCounts").textContent = "0 / 0 / 0";
        document.getElementById("content").innerHTML = '<div class="empty">Select a deck in MyGO Client.</div>';
        return;
      }
      document.getElementById("deckName").textContent = dl.name || data.active_deck || "Active Deck";
      document.getElementById("deckCounts").textContent =
        "M " + (dl.main_count || 0) + " · E " + (dl.extra_count || 0) + " · S " + (dl.side_count || 0);
      let out = renderSection("Main Deck (" + (dl.main_count || 0) + ")", dl.main);
      out += renderSection("Extra Deck (" + (dl.extra_count || 0) + ")", dl.extra);
      if (showSide) {
        out += renderSection("Side Deck (" + (dl.side_count || 0) + ")", dl.side);
      }
      document.getElementById("content").innerHTML = out || '<div class="empty">Deck is empty.</div>';
    } catch (_) {}
  }

  refresh();
  setInterval(refresh, 2500);
})();
</script>
</body>
</html>
`
