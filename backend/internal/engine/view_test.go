package engine_test

import (
	"reflect"
	"testing"

	"github.com/jdgomez/arkham-project/backend/internal/content"

	"github.com/jdgomez/arkham-project/backend/internal/engine"
)

func TestDemoViewShowsTheBoardAndBothInvestigators(t *testing.T) {
	view := viewOf(t, demoGame(t))

	wantBoard := []content.Area{
		{ID: "unvisited-isle", Name: "Unvisited Isle", Connections: []string{"merchant-district-streets"}},
		{ID: "river-docks", Name: "River Docks", Connections: []string{"merchant-district-streets"}},
		{ID: "the-unnamable", Name: "The Unnamable", Connections: []string{"merchant-district-streets"}},
		{ID: "administration", Name: "Administration", Connections: []string{"miskatonic-u-streets"}},
		{ID: "library", Name: "Library", Connections: []string{"miskatonic-u-streets"}},
		{ID: "science-building", Name: "Science Building", Connections: []string{"miskatonic-u-streets"}},
		{
			ID: "merchant-district-streets", Name: "Merchant District Streets",
			Connections: []string{"unvisited-isle", "river-docks", "the-unnamable", "miskatonic-u-streets"},
		},
		{
			ID: "miskatonic-u-streets", Name: "Miskatonic U. Streets",
			Connections: []string{"administration", "library", "science-building", "merchant-district-streets"},
		},
	}
	if !reflect.DeepEqual(view.Board, wantBoard) {
		t.Errorf("board = %+v, want %+v", view.Board, wantBoard)
	}
	wantInvestigators := []engine.InvestigatorView{
		{
			ID: "mandy-thompson", Name: "Mandy Thompson", Location: "library",
			Sanity: 5, MaxSanity: 5, Stamina: 5, MaxStamina: 5, Focus: 2,
			Skills: engine.Skills{Speed: 1, Sneak: 5, Fight: 0, Will: 5, Lore: 1, Luck: 3},
			Money:  6, Clues: 4, FocusLeft: 2,
		},
		{
			ID: "michael-mcglen", Name: "Michael McGlen", Location: "river-docks",
			Sanity: 3, MaxSanity: 3, Stamina: 7, MaxStamina: 7, Focus: 1,
			Skills: engine.Skills{Speed: 2, Sneak: 4, Fight: 3, Will: 4, Lore: 0, Luck: 3},
			Money:  8, Clues: 0, FocusLeft: 1,
		},
	}
	if !reflect.DeepEqual(view.Investigators, wantInvestigators) {
		t.Errorf("investigators = %+v, want %+v", view.Investigators, wantInvestigators)
	}
	if view.FirstPlayer != "mandy-thompson" {
		t.Errorf("first player = %q, want %q", view.FirstPlayer, "mandy-thompson")
	}
	wantAncientOne := content.AncientOne{ID: "azathoth", Name: "Azathoth"}
	if view.AncientOne != wantAncientOne {
		t.Errorf("ancient one = %+v, want %+v", view.AncientOne, wantAncientOne)
	}
}
