package data

import "testing"

func TestReplayMetaBookmarksAndTags(t *testing.T) {
	root := t.TempDir()

	st := LoadReplayMeta(root)
	if !st.ToggleStar(`C:\replays\finals_g3.yrpX`) {
		t.Fatalf("expected ToggleStar to return true")
	}
	if !st.ToggleTag(`C:\replays\finals_g3.yrpX`, "Tournament") {
		t.Fatalf("expected ToggleTag(Tournament) to add tag")
	}
	st.ToggleTag(`C:\replays\finals_g3.yrpX`, "Comeback")

	if err := SaveReplayMeta(root, st); err != nil {
		t.Fatalf("SaveReplayMeta failed: %v", err)
	}

	reloaded := LoadReplayMeta(root)
	meta := reloaded.Get("finals_g3.yrpX")
	if !meta.Starred || len(meta.Tags) != 2 {
		t.Fatalf("expected starred replay with 2 tags, got %+v", meta)
	}
	if !reloaded.Matches("finals_g3.yrpX", "finals_g3", "Tournament", "comeback", true) {
		t.Fatalf("expected replay to match tag, query, and starred filter")
	}
	if reloaded.Matches("other.yrpX", "other", "", "", true) {
		t.Fatalf("expected unstarred replay not to match starredOnly")
	}

	// Rename & Delete sync
	reloaded.Rename("finals_g3.yrpX", "regional_finals.yrpX")
	if !reloaded.Get("regional_finals.yrpX").Starred {
		t.Fatalf("expected Rename to preserve bookmark")
	}
	reloaded.Delete("regional_finals.yrpX")
	if reloaded.Get("regional_finals.yrpX").Starred {
		t.Fatalf("expected Delete to remove metadata")
	}
}
