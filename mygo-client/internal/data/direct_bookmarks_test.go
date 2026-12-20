package data

import "testing"

func TestDirectServerBookmarksAndRecents(t *testing.T) {
	root := t.TempDir()

	// Save two bookmarks and verify alphabetical sorting + reload
	st, err := SaveDirectBookmark(root, DirectServerEntry{Name: "Friend LAN", Host: "192.168.1.42", Port: 7911, Pass: "M#lan"})
	if err != nil {
		t.Fatalf("SaveDirectBookmark failed: %v", err)
	}
	st, err = SaveDirectBookmark(root, DirectServerEntry{Name: "Alpha SrvPro", Host: "play.example.org", Port: 7911, IsSrvPro: true})
	if err != nil {
		t.Fatalf("SaveDirectBookmark failed: %v", err)
	}
	if len(st.Bookmarks) != 2 || st.Bookmarks[0].Name != "Alpha SrvPro" {
		t.Fatalf("expected sorted bookmarks, got %+v", st.Bookmarks)
	}

	// Record recents, verify deduplication & move-to-front
	_, _ = RecordRecentDirectServer(root, DirectServerEntry{Host: "10.0.0.5", Port: 7911})
	_, _ = RecordRecentDirectServer(root, DirectServerEntry{Host: "127.0.0.1", Port: 7911})
	st, err = RecordRecentDirectServer(root, DirectServerEntry{Host: "10.0.0.5", Port: 7911})
	if err != nil {
		t.Fatalf("RecordRecentDirectServer failed: %v", err)
	}
	if len(st.Recents) != 2 || st.Recents[0].Host != "10.0.0.5" {
		t.Fatalf("expected deduplicated recents with 10.0.0.5 first, got %+v", st.Recents)
	}

	// Delete bookmark & clear recents
	st, err = DeleteDirectBookmark(root, "alpha srvpro")
	if err != nil || len(st.Bookmarks) != 1 {
		t.Fatalf("expected 1 bookmark after delete, got %+v (err=%v)", st.Bookmarks, err)
	}
	st, err = ClearRecentDirectServers(root)
	if err != nil || len(st.Recents) != 0 || len(st.Bookmarks) != 1 {
		t.Fatalf("expected recents cleared and bookmarks preserved, got %+v (err=%v)", st, err)
	}
}
