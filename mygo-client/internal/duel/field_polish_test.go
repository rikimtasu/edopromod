package duel

import (
	"testing"

	"edopromod/mygo-client/internal/data"
)

func TestImpermColumnMirrorMapping(t *testing.T) {
	st := &DuelState{}
	// Player 0 activates Infinite Impermanence in column 1 (seq 1).
	st.MarkImpermColumn(0, 1)
	if !st.IsColumnImpermed(0, LocMZone, 1) || !st.IsColumnImpermed(0, LocSZone, 1) {
		t.Fatalf("expected P0 seq 1 MZone/SZone to be marked impermed")
	}
	// Opponent's mirrored column is 4 - 1 = 3.
	if !st.IsColumnImpermed(1, LocMZone, 3) || !st.IsColumnImpermed(1, LocSZone, 3) {
		t.Fatalf("expected P1 mirrored seq 3 to be marked impermed")
	}
	if st.IsColumnImpermed(0, LocMZone, 0) || st.IsColumnImpermed(0, LocHand, 1) {
		t.Fatalf("unexpected imperm flag on non-matching column or hand")
	}
}

func TestInvisibleLingeringEffectsExtraction(t *testing.T) {
	cases := []struct {
		id   uint32
		name string
		want string
	}{
		{23434538, `Maxx "C"`, `Maxx "C" Active`},
		{91800273, "Dimension Shifter", "Shifter (All -> Banish)"},
		{94145021, "Droll & Lock Bird", "Droll (No Adds)"},
		{24224830, "Called by the Grave", "Called By (GY Negate)"},
	}
	for _, tc := range cases {
		locks := ExtractTurnLocks(1, &data.Card{ID: tc.id, Name: tc.name})
		found := false
		for _, lk := range locks {
			if lk.Label == tc.want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected lingering lock %q for %s (%d), got %+v", tc.want, tc.name, tc.id, locks)
		}
	}
}
