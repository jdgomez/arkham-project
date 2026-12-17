package engine

import (
	"fmt"

	"github.com/jdgomez/arkham-project/backend/internal/content"
)

// InvestigatorView is an investigator as the player sees them.
type InvestigatorView struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Location   string `json:"location"`
	Sanity     int    `json:"sanity"`
	MaxSanity  int    `json:"maxSanity"`
	Stamina    int    `json:"stamina"`
	MaxStamina int    `json:"maxStamina"`
	Focus      int    `json:"focus"`
	Skills     Skills `json:"skills"`
	Money      int    `json:"money"`
	Clues      int    `json:"clues"`
	FocusLeft  int    `json:"focusLeft"`
	MovesLeft  int    `json:"movesLeft"`
}

// Skills are the six skill values an investigator has at their current slider
// positions.
type Skills struct {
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
	Turn             int                `json:"turn"`
	Phase            Phase              `json:"phase"`
	Board            []content.Area     `json:"board"`
	Investigators    []InvestigatorView `json:"investigators"`
	AncientOne       content.AncientOne `json:"ancientOne"`
	FirstPlayer      string             `json:"firstPlayer"`
	Active           string             `json:"active"`
	AvailableActions []Action           `json:"availableActions"`
	Events           []string           `json:"events"`
	LastCheck        *CheckRecord       `json:"lastCheck"`
	Choice           *Choice            `json:"choice"`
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
	actions, err := AvailableActions(loaded, game)
	if err != nil {
		return PlayerView{}, fmt.Errorf("composing view: %w", err)
	}
	return PlayerView{
		Turn:             game.Turn,
		Phase:            game.Phase,
		Board:            loaded.Areas(),
		Investigators:    investigators,
		AncientOne:       ancientOne,
		FirstPlayer:      game.FirstPlayer,
		Active:           game.Active,
		AvailableActions: actions,
		Events:           append([]string{}, game.Events...),
		LastCheck:        game.LastCheck,
		Choice:           game.Choice,
	}, nil
}

func investigatorsOf(loaded content.Content, game Game) ([]InvestigatorView, error) {
	investigators := []InvestigatorView{}
	for _, state := range game.Investigators {
		investigator, ok := loaded.Investigator(state.ID)
		if !ok {
			return nil, fmt.Errorf("composing view: investigator %q does not exist", state.ID)
		}
		skills, err := skillsAt(investigator.Sliders, state.Sliders)
		if err != nil {
			return nil, fmt.Errorf("composing view: investigator %q: %w", state.ID, err)
		}
		movesLeft, err := movesLeftInMovement(loaded, game, state)
		if err != nil {
			return nil, fmt.Errorf("composing view: %w", err)
		}
		investigators = append(investigators, InvestigatorView{
			ID: state.ID, Name: investigator.Name, Location: state.Location,
			Sanity: state.Sanity, MaxSanity: investigator.Sanity,
			Stamina: state.Stamina, MaxStamina: investigator.Stamina,
			Focus:  investigator.Focus,
			Skills: skills,
			Money:  state.Money, Clues: state.Clues,
			FocusLeft: state.Focus - state.FocusSpent,
			MovesLeft: movesLeft,
		})
	}
	return investigators, nil
}

// skillsAt reads the skills off the sheet at the given slider positions.
func skillsAt(sheet content.Sliders, at SliderSettings) (Skills, error) {
	pairs := []struct {
		pair     content.SliderPair
		position int
	}{{sheet.SpeedSneak, at.SpeedSneak}, {sheet.FightWill, at.FightWill}, {sheet.LoreLuck, at.LoreLuck}}
	for _, p := range pairs {
		if p.position < 0 || p.position >= len(p.pair) {
			return Skills{}, fmt.Errorf("slider position %d is outside the sheet", p.position)
		}
	}
	speedSneak, fightWill, loreLuck := pairs[0].pair[at.SpeedSneak], pairs[1].pair[at.FightWill], pairs[2].pair[at.LoreLuck]
	return Skills{
		Speed: speedSneak[0], Sneak: speedSneak[1],
		Fight: fightWill[0], Will: fightWill[1],
		Lore: loreLuck[0], Luck: loreLuck[1],
	}, nil
}

// movesLeftInMovement is the movement points the investigator has left; it is
// 0 outside Movement, when no points can be spent.
func movesLeftInMovement(loaded content.Content, game Game, state InvestigatorState) (int, error) {
	if game.Phase != PhaseMovement {
		return 0, nil
	}
	return movesLeft(loaded, state)
}
