package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jdgomez/arkham-project/backend/internal/api"
	"github.com/jdgomez/arkham-project/backend/internal/contentyaml"
	"github.com/jdgomez/arkham-project/backend/internal/engine"
	"github.com/jdgomez/arkham-project/backend/internal/games"
)

func newServer(t *testing.T) http.Handler {
	t.Helper()
	loaded, err := contentyaml.Load(os.DirFS("../../../content"))
	if err != nil {
		t.Fatalf("loading content: %v", err)
	}
	store, err := games.NewDemo(loaded)
	if err != nil {
		t.Fatalf("setting up the demo game: %v", err)
	}
	return api.NewHandler(store, loaded)
}

func get(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	response := httptest.NewRecorder()
	newServer(t).ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
	return response
}

func TestGetDemoGameReturnsTheTurnAndPhase(t *testing.T) {
	response := get(t, "/games/demo")

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if contentType := response.Header().Get("Content-Type"); contentType != "application/json" {
		t.Errorf("Content-Type = %q, want %q", contentType, "application/json")
	}
	var view struct {
		Turn  int    `json:"turn"`
		Phase string `json:"phase"`
	}
	if err := json.NewDecoder(response.Body).Decode(&view); err != nil {
		t.Fatalf("decoding body: %v", err)
	}
	if view.Turn != 1 || view.Phase != "Upkeep" {
		t.Errorf("view = turn %d, phase %q; want turn 1, phase \"Upkeep\"", view.Turn, view.Phase)
	}
}

type view struct {
	Turn             int    `json:"turn"`
	Phase            string `json:"phase"`
	AvailableActions []struct {
		Type string `json:"type"`
	} `json:"availableActions"`
}

func decodeView(t *testing.T, response *httptest.ResponseRecorder) view {
	t.Helper()
	var decoded view
	if err := json.NewDecoder(response.Body).Decode(&decoded); err != nil {
		t.Fatalf("decoding body: %v", err)
	}
	return decoded
}

func TestGetDemoGameListsTheUpkeepActionsOfTheActiveInvestigator(t *testing.T) {
	decoded := decodeView(t, get(t, "/games/demo"))

	var types []string
	for _, action := range decoded.AvailableActions {
		types = append(types, action.Type)
	}
	want := []string{"Shift slider", "Shift slider", "Shift slider", "Done"}
	if !slices.Equal(types, want) {
		t.Errorf("available action types = %v, want %v", types, want)
	}
}

func post(handler http.Handler, path, body string) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
	return response
}

func TestPostDoneForEachInvestigatorReturnsTheMovementState(t *testing.T) {
	server := newServer(t)
	post(server, "/games/demo/actions", `{"type":"Done"}`)

	response := post(server, "/games/demo/actions", `{"type":"Done"}`)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	decoded := decodeView(t, response)
	if decoded.Turn != 1 || decoded.Phase != "Movement" {
		t.Errorf("view = turn %d, phase %q; want turn 1, phase \"Movement\"", decoded.Turn, decoded.Phase)
	}
}

func TestPostAnActionThatIsNotAvailableIsRejectedAndTheGameIsUnchanged(t *testing.T) {
	server := newServer(t)

	response := post(server, "/games/demo/actions", `{"type":"Dance"}`)

	if response.Code < 400 || response.Code >= 500 {
		t.Errorf("status = %d, want 4xx", response.Code)
	}
	after := httptest.NewRecorder()
	server.ServeHTTP(after, httptest.NewRequest(http.MethodGet, "/games/demo", nil))
	decoded := decodeView(t, after)
	if decoded.Turn != 1 || decoded.Phase != "Upkeep" {
		t.Errorf("game = turn %d, phase %q; want it unchanged: turn 1, phase \"Upkeep\"", decoded.Turn, decoded.Phase)
	}
}

func TestSimultaneousActionsAreAllApplied(t *testing.T) {
	const turns = 20
	const burst = 100 // concurrent End phase posts per turn; only the two phases after Arkham Encounters can succeed
	server := newServer(t)

	var applied atomic.Int64
	for range turns {
		// Upkeep, Movement and Arkham Encounters end with an Action for each investigator, so they stay serial.
		post(server, "/games/demo/actions", `{"type":"Done"}`)
		post(server, "/games/demo/actions", `{"type":"Done"}`)
		post(server, "/games/demo/actions", `{"type":"End movement"}`)
		post(server, "/games/demo/actions", `{"type":"End movement"}`)
		post(server, "/games/demo/actions", `{"type":"Draw encounter"}`)
		// A failed check waits for Mandy's ability or the roll; there is nothing to keep when the check passed.
		post(server, "/games/demo/actions", `{"type":"Keep roll"}`)
		post(server, "/games/demo/actions", `{"type":"Draw encounter"}`)
		post(server, "/games/demo/actions", `{"type":"Keep roll"}`)
		// A choice offered by a card is declined; without a pending choice this is rejected and changes nothing.
		post(server, "/games/demo/actions", `{"type":"Decline"}`)
		var wg sync.WaitGroup
		for range burst {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if post(server, "/games/demo/actions", `{"type":"End phase"}`).Code == http.StatusOK {
					applied.Add(1)
				}
			}()
		}
		wg.Wait()
	}

	after := httptest.NewRecorder()
	server.ServeHTTP(after, httptest.NewRequest(http.MethodGet, "/games/demo", nil))
	decoded := decodeView(t, after)
	if decoded.Turn != 21 || decoded.Phase != "Upkeep" {
		t.Errorf("game = turn %d, phase %q; want turn 21, phase \"Upkeep\"", decoded.Turn, decoded.Phase)
	}
	if want := int64(turns * 2); applied.Load() != want {
		t.Errorf("applied End phase posts = %d, want %d", applied.Load(), want)
	}
}

func TestPostWithAnOversizedBodyIsRejected(t *testing.T) {
	body := `{"type":"` + strings.Repeat("x", 1<<20) + `"}`

	response := post(newServer(t), "/games/demo/actions", body)

	if response.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want %d", response.Code, http.StatusRequestEntityTooLarge)
	}
}

func TestPostToAnUnknownGameReturnsNotFound(t *testing.T) {
	response := post(newServer(t), "/games/unknown/actions", `{"type":"End phase"}`)

	if response.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", response.Code, http.StatusNotFound)
	}
}

func TestGetUnknownGameReturnsNotFound(t *testing.T) {
	response := get(t, "/games/unknown")

	if response.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", response.Code, http.StatusNotFound)
	}
}

// A game that refers to content that does not exist cannot be shown, so an
// Action on it fails and must leave the game as it was.
func TestPostThatCannotComposeTheViewFailsAndTheGameIsUnchanged(t *testing.T) {
	loaded, err := contentyaml.Load(os.DirFS("../../../content"))
	if err != nil {
		t.Fatalf("loading content: %v", err)
	}
	broken := engine.Game{Turn: 1, Phase: engine.PhaseUpkeep, AncientOne: "not-in-content"}
	store := games.NewMemory()
	store.Put("broken", broken)

	response := post(api.NewHandler(store, loaded), "/games/broken/actions", `{"type":"End phase"}`)

	if response.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", response.Code, http.StatusInternalServerError)
	}
	after, _ := store.Get("broken")
	if !reflect.DeepEqual(after, broken) {
		t.Errorf("game = %+v, want it unchanged: %+v", after, broken)
	}
}

// A game whose active investigator is not in the game is corrupt: showing it
// and acting on it fail loudly, never as a normal-looking turn.
func corruptServer(t *testing.T) (http.Handler, *games.Memory, engine.Game) {
	t.Helper()
	loaded, err := contentyaml.Load(os.DirFS("../../../content"))
	if err != nil {
		t.Fatalf("loading content: %v", err)
	}
	corrupt, err := engine.DemoGame(loaded)
	if err != nil {
		t.Fatalf("setting up the demo game: %v", err)
	}
	corrupt.Active = "ghost"
	store := games.NewMemory()
	store.Put("corrupt", corrupt)
	return api.NewHandler(store, loaded), store, corrupt
}

func TestGetAGameWithAnUnknownInvestigatorFails(t *testing.T) {
	handler, _, _ := corruptServer(t)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/games/corrupt", nil))

	if response.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", response.Code, http.StatusInternalServerError)
	}
}

func TestPostOnAGameWithAnUnknownInvestigatorFailsAndTheGameIsUnchanged(t *testing.T) {
	handler, store, corrupt := corruptServer(t)

	response := post(handler, "/games/corrupt/actions", `{"type":"Done"}`)

	if response.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", response.Code, http.StatusInternalServerError)
	}
	after, _ := store.Get("corrupt")
	if !reflect.DeepEqual(after, corrupt) {
		t.Errorf("game = %+v, want it unchanged: %+v", after, corrupt)
	}
}
