package duel

import (
	"context"
	"os"
	"testing"
	"time"

	"edopromod/mygo-client/internal/data"
)

// Opt in explicitly. Exercise only the normal server browser requests;
// no player info, join, create, or chat packets are sent.
func TestConfiguredServerBrowserLive(t *testing.T) {
	root := os.Getenv("EDOPRO_LIVE_SERVER_ROOT")
	if root == "" {
		t.Skip("set EDOPRO_LIVE_SERVER_ROOT to a game folder")
	}
	for _, srv := range data.LoadServers(root) {
		t.Run(srv.Name, func(t *testing.T) {
			t.Parallel()
			probe, stop := context.WithTimeout(context.Background(), 4*time.Second)
			s := data.ProbeServers(probe, []data.ServerConfig{srv})[0]
			stop()
			if !s.Online {
				t.Error("duel service unreachable")
			}
			if s.IsWebSocket() && s.Online {
				c, err := dialWebSocket(s.ConnectHost(), 8*time.Second)
				if err != nil {
					t.Error(err)
				} else {
					c.Close()
					t.Log("WebSocket upgrade OK")
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
			defer cancel()
			rooms, source, err := data.FetchRooms(ctx, s, nil)
			if err != nil {
				t.Error(err)
			}
			t.Logf("%s | %d ms | %s (%d)", s.Name, s.PingMs, source, len(rooms))
		})
	}
}
