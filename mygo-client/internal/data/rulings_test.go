package data

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSelectRelevantQAIDs(t *testing.T) {
	t.Run("single card bounded descending", func(t *testing.T) {
		res := SelectRelevantQAIDs([]CardQAIndexEntry{
			{CID: 12950, QAIDs: []int{6417, 10690, 7315, 10690, 9465}},
		}, 3)
		if res.Strategy != "bounded_single_card_qa_index" {
			t.Fatalf("unexpected strategy %q", res.Strategy)
		}
		want := []int{10690, 9465, 7315}
		if len(res.IDs) != len(want) {
			t.Fatalf("got %v, want %v", res.IDs, want)
		}
		for i := range want {
			if res.IDs[i] != want[i] {
				t.Fatalf("idx %d: got %d, want %d", i, res.IDs[i], want[i])
			}
		}
	})

	t.Run("two cards exact intersection", func(t *testing.T) {
		res := SelectRelevantQAIDs([]CardQAIndexEntry{
			{CID: 12950, QAIDs: []int{6417, 7315, 9465}},
			{CID: 5551, QAIDs: []int{1111, 6417, 9465}},
		}, 6)
		if res.Strategy != "exact_card_intersection" {
			t.Fatalf("unexpected strategy %q", res.Strategy)
		}
		if res.IntersectionPoolSize != 2 {
			t.Fatalf("got intersection pool %d, want 2", res.IntersectionPoolSize)
		}
		if len(res.IDs) != 2 || res.IDs[0] != 9465 || res.IDs[1] != 6417 {
			t.Fatalf("unexpected IDs: %v", res.IDs)
		}
	})

	t.Run("two cards disjoint returns no direct intersection", func(t *testing.T) {
		res := SelectRelevantQAIDs([]CardQAIndexEntry{
			{CID: 12950, QAIDs: []int{6417, 7315}},
			{CID: 4007, QAIDs: []int{1001, 1002}},
		}, 6)
		if res.Strategy != "no_direct_intersection" || len(res.IDs) != 0 {
			t.Fatalf("got strategy=%q ids=%v, want empty no_direct_intersection", res.Strategy, res.IDs)
		}
	})
}

func TestNormalizeRulingName(t *testing.T) {
	if got := NormalizeRulingName("Ash Blossom & Joyous Spring"); got != "ashblossomjoyousspring" {
		t.Fatalf("got %q", got)
	}
	if got := NormalizeRulingName("「灰流うらら」"); got != "灰流うらら" {
		t.Fatalf("got %q", got)
	}
}

func TestRulingClientFetchCardAndInteraction(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/data/idx/card/name/en":
			_ = json.NewEncoder(w).Encode(map[string][]int{
				"Ash Blossom & Joyous Spring": {12950},
				"Called by the Grave":         {13619},
				"Reckless Greed":              {5551},
			})
		case "/data/card/12950":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"cardId":  12950,
				"qaIndex": []int{6417, 15000},
				"faqData": map[string]any{
					"meta": map[string]any{
						"en": map[string]any{"date": "2024-01-10"},
					},
					"entries": map[string]any{
						"0": []map[string]string{
							{"en": "This card's effect is a Quick Effect that activates in your hand."},
						},
					},
				},
			})
		case "/data/card/13619":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"cardId":  13619,
				"qaIndex": []int{15000, 15001},
			})
		case "/data/qa/6417":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"cards": []int{5551, 12950},
				"tags":  []string{"k:Chain"},
				"qaData": map[string]any{
					"en": map[string]any{
						"id":       6417,
						"title":    "Negating <<5551>> with <<12950>>",
						"question": "If <<12950>> negates <<5551>>, what happens?",
						"answer":   "The effect of <<5551>> is negated.",
						"thisSrc":  map[string]any{"date": "2017-08-07"},
					},
				},
			})
		case "/data/qa/15000":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"cards": []int{12950, 13619},
				"tags":  []string{"k:Chain", "k:Effect"},
				"qaData": map[string]any{
					"en": map[string]any{
						"id":       15000,
						"title":    "<<13619>> chained to <<12950>>",
						"question": "Can I chain <<13619>> to <<12950>>?",
						"answer":   "Yes, because <<12950>> is discarded to the GY as cost.",
						"thisSrc":  map[string]any{"date": "2020-05-01"},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	db := &CardDB{
		Cards: map[uint32]*Card{
			14558127: {ID: 14558127, Name: "Ash Blossom & Joyous Spring", NameEN: "Ash Blossom & Joyous Spring"},
			14558128: {ID: 14558128, Alias: 14558127, Name: "Ash Blossom & Joyous Spring", NameEN: "Ash Blossom & Joyous Spring"},
			24224830: {ID: 24224830, Name: "Called by the Grave", NameEN: "Called by the Grave"},
		},
	}
	db.Sorted = []*Card{db.Cards[14558127], db.Cards[14558128], db.Cards[24224830]}

	client := NewRulingClientWithOptions(srv.URL, t.TempDir(), srv.Client())

	// Even an alternate art print (14558128 -> alias 14558127) resolves cleanly!
	rulings, err := client.FetchCardRulings(context.Background(), db, db.Cards[14558128], "en", 6)
	if err != nil {
		t.Fatalf("FetchCardRulings failed: %v", err)
	}
	if rulings.CID != 12950 {
		t.Fatalf("got CID %d, want 12950", rulings.CID)
	}
	if len(rulings.FAQGroups) != 1 || len(rulings.FAQGroups[0].Entries) != 1 {
		t.Fatalf("unexpected FAQGroups: %+v", rulings.FAQGroups)
	}
	if len(rulings.QAs) != 2 || rulings.QAs[0].ID != 15000 {
		t.Fatalf("expected newest QA 15000 first, got %+v", rulings.QAs)
	}
	if !strings.Contains(rulings.QAs[0].Answer, "Ash Blossom & Joyous Spring") {
		t.Fatalf("expected <<12950>> token resolved, got %q", rulings.QAs[0].Answer)
	}
	if rulings.QAs[0].OfficialURL != "https://www.db.yugioh-card.com/yugiohdb/faq_search.action?fid=15000&ope=5&request_locale=ja" {
		t.Fatalf("unexpected official URL: %q", rulings.QAs[0].OfficialURL)
	}

	// Verify mentioned card links back to local CardDB passcode!
	foundCalledBy := false
	for _, ref := range rulings.QAs[0].MentionedCards {
		if ref.CID == 13619 && ref.Passcode == 24224830 {
			foundCalledBy = true
		}
	}
	if !foundCalledBy {
		t.Fatalf("expected Called by the Grave passcode 24224830 in MentionedCards, got %+v", rulings.QAs[0].MentionedCards)
	}

	// Two-card interaction lookup should intersect to QA 15000!
	inter, err := client.FetchInteractionRulings(context.Background(), db, db.Cards[14558127], db.Cards[24224830], "en", 6)
	if err != nil {
		t.Fatalf("FetchInteractionRulings failed: %v", err)
	}
	if inter.Strategy != "exact_card_intersection" || len(inter.QAs) != 1 || inter.QAs[0].ID != 15000 {
		t.Fatalf("unexpected interaction result: %+v", inter)
	}
}
