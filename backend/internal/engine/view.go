package engine

import (
	"fmt"

	"github.com/jdgomez/arkham-project/backend/internal/content"
)

// InvestigatorView is an investigator as the player sees them.
type InvestigatorView struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Location string `json:"location"`
	Sanity   int    `json:"sanity"`
	Stamina  int    `json:"stamina"`
	Focus    int    `json:"focus"`
	Money    int    `json:"money"`
	Clues    int    `json:"clues"`
	// Skills are the values the sliders show now.
	Skills SkillsView `json:"skills"`
}

// SkillsView is the current value of each skill.
type SkillsView struct {
	Speed int `json:"speed"`
	Sneak int `json:"sneak"`
	Fight int `json:"fight"`
	Will  int `json:"will"`
	Lore  int `json:"lore"`
	Luck  int `json:"luck"`
}

// PlayerView is what the player sees of a game. It leaves out what they must
// not see, such as the seed.
type PlayerView struct {
	Turn          int                `json:"turn"`
	Phase         Phase              `json:"phase"`
	Board         []content.Area     `json:"board"`
	Investigators []InvestigatorView `json:"investigators"`
	AncientOne    content.AncientOne `json:"ancientOne"`
	// FirstPlayer is the id of the first player.
	FirstPlayer      string   `json:"firstPlayer"`
	AvailableActions []Action `json:"availableActions"`
	// Events are the recent happenings, oldest first.
	Events []string `json:"events"`
	// LastRoll is the latest skill check, absent before any.
	LastRoll *LastRoll `json:"lastRoll,omitempty"`
}

// ViewOf composes the player's view of a game: the content its ids refer to,
// the game state and the Available Actions. It fails if the game refers to
// content that does not exist.
func ViewOf(loaded content.Content, game Game) (PlayerView, error) {
	investigators, err := investigatorsOf(loaded, game)
	if err != nil {
		return PlayerView{}, err
	}
	ancientOne, ok := loaded.AncientOne(game.AncientOne)
	if !ok {
		return PlayerView{}, fmt.Errorf("composing view: Ancient One %q does not exist", game.AncientOne)
	}
	return PlayerView{
		Turn:             game.Turn,
		Phase:            game.Phase,
		Board:            loaded.Areas(),
		Investigators:    investigators,
		AncientOne:       ancientOne,
		FirstPlayer:      game.FirstPlayer,
		AvailableActions: AvailableActions(loaded, game),
		Events:           append([]string{}, game.Events...),
		LastRoll:         game.LastRoll,
	}, nil
}

func investigatorsOf(loaded content.Content, game Game) ([]InvestigatorView, error) {
	investigators := []InvestigatorView{}
	for _, state := range game.Investigators {
		investigator, ok := loaded.Investigator(state.ID)
		if !ok {
			return nil, fmt.Errorf("composing view: investigator %q does not exist", state.ID)
		}
		investigators = append(investigators,
			InvestigatorView{
				ID: state.ID, Name: investigator.Name, Location: state.Location,
				Sanity: state.Sanity, Stamina: state.Stamina, Focus: investigator.Focus,
				Money: state.Money, Clues: state.Clues,
				Skills: skillsOf(investigator.Sliders, state.Sliders),
			})
	}
	return investigators, nil
}

func skillsOf(sheet content.Sliders, at SliderPositions) SkillsView {
	return SkillsView{
		Speed: sheet.Speed[at.SpeedSneak], Sneak: sheet.Sneak[at.SpeedSneak],
		Fight: sheet.Fight[at.FightWill], Will: sheet.Will[at.FightWill],
		Lore: sheet.Lore[at.LoreLuck], Luck: sheet.Luck[at.LoreLuck],
	}
}
