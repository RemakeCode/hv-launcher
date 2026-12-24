package server

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"hv-launcher/internal/model"
)

type testRuntimeInspector struct {
	statuses       map[model.LaunchMode]model.RuntimeStatus
	inspectedModes []model.LaunchMode
}

func (i *testRuntimeInspector) Inspect(mode model.LaunchMode) model.RuntimeStatus {
	i.inspectedModes = append(i.inspectedModes, mode)
	return i.statuses[mode]
}

func availableTestRuntimes() *testRuntimeInspector {
	return &testRuntimeInspector{statuses: map[model.LaunchMode]model.RuntimeStatus{
		model.ModeLinUwUxRuntime: {
			State: model.RuntimeStateAvailable,
			Path:  "/home/deck/.local/bin/linuwux",
		},
		model.ModeArtituxRuntime: {
			State: model.RuntimeStateAvailable,
			Path:  "/home/deck/.local/bin/artitux",
		},
	}}
}

func TestPerGameModeValidation(t *testing.T) {
	service, _, store, _ := newTestService(t)
	// Selecting a launch mode only requires its installation to be available.
	service.options.Inspector.Paths.CPUInfo = ""
	runtimeInspector := availableTestRuntimes()
	service.options.Inspector.Runtime = runtimeInspector

	enabled := perform(service.Handler(), http.MethodPost, "/v1/games/10/enable", `{"name":"Runtime Game","shortcut":true,"currentLaunch":"%command%","mode":"linuwux-runtime"}`)
	if enabled.Code != http.StatusOK {
		t.Fatalf("enable returned %d: %s", enabled.Code, enabled.Body.String())
	}
	game, _ := store.Game("10")
	if game.Mode != model.ModeLinUwUxRuntime || !strings.Contains(game.ManagedLaunch, "linuwux' %command%") {
		t.Fatalf("managed game = %+v", game)
	}

	artitux := perform(service.Handler(), http.MethodPost, "/v1/games/11/enable", `{"name":"Artitux Game","shortcut":true,"currentLaunch":"ARTITUX_VBS20=1 %command%","mode":"artitux-runtime","params":[{"name":"ARTITUX_CPU_CAP","value":0}]}`)
	if artitux.Code != http.StatusOK {
		t.Fatalf("Artitux enable returned %d: %s", artitux.Code, artitux.Body.String())
	}
	var result model.ManageGameResponse
	if err := json.Unmarshal(artitux.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Mode != model.ModeArtituxRuntime {
		t.Fatalf("enable response mode = %q, want %q", result.Mode, model.ModeArtituxRuntime)
	}
	artituxGame, _ := store.Game("11")
	if artituxGame.Mode != model.ModeArtituxRuntime || !strings.HasPrefix(artituxGame.ManagedLaunch, "ARTITUX_VBS20=1 ARTITUX_CPU_CAP=0 ") ||
		!strings.Contains(artituxGame.ManagedLaunch, "'/home/deck/.local/bin/artitux'") {
		t.Fatalf("Artitux game = %+v", artituxGame)
	}

	override := perform(service.Handler(), http.MethodPost, "/v1/games/12/enable", `{"name":"Proton Override","shortcut":true,"currentLaunch":"","mode":"proton"}`)
	if override.Code != http.StatusOK {
		t.Fatalf("override returned %d: %s", override.Code, override.Body.String())
	}
	if protonGame, _ := store.Game("12"); protonGame.Mode != model.ModeProton || strings.Contains(protonGame.ManagedLaunch, "linuwux' %command%") {
		t.Fatalf("per-game override = %+v", protonGame)
	}

	unreleased := perform(service.Handler(), http.MethodPost, "/v1/games/13/enable", `{"name":"Game","shortcut":true,"currentLaunch":"%command%","mode":"runtime"}`)
	if unreleased.Code != http.StatusConflict {
		t.Fatalf("unsupported mode returned %d: %s", unreleased.Code, unreleased.Body.String())
	}
	if _, ok := store.Game("13"); ok {
		t.Fatal("unsupported mode was persisted")
	}

	wantInspectedModes := []model.LaunchMode{model.ModeLinUwUxRuntime, model.ModeArtituxRuntime}
	if !slices.Equal(runtimeInspector.inspectedModes, wantInspectedModes) {
		t.Fatalf("inspected modes = %v, want %v", runtimeInspector.inspectedModes, wantInspectedModes)
	}
}

func TestArtituxWrapperPathComesFromInspection(t *testing.T) {
	service, _, store, _ := newTestService(t)
	local := "/home/deck/.local/bin/artitux"
	service.options.Inspector.Runtime = &testRuntimeInspector{statuses: map[model.LaunchMode]model.RuntimeStatus{
		model.ModeLinUwUxRuntime: {State: model.RuntimeStateAbsent},
		model.ModeArtituxRuntime: {
			State: model.RuntimeStateAvailable, Path: local,
		},
	}}

	response := perform(service.Handler(), http.MethodPost, "/v1/games/10/enable", `{"name":"Game","shortcut":true,"currentLaunch":"%command%","mode":"artitux-runtime"}`)
	if response.Code != http.StatusOK {
		t.Fatalf("enable returned %d: %s", response.Code, response.Body.String())
	}
	game, _ := store.Game("10")
	if !strings.Contains(game.ManagedLaunch, "'"+local+"'") {
		t.Fatalf("managed launch did not use the inspected wrapper: %q", game.ManagedLaunch)
	}
}

func TestUnavailableMethodIsRejectedWithoutPersistence(t *testing.T) {
	service, _, store, _ := newTestService(t)
	for _, body := range []string{
		`{"name":"Missing mode","shortcut":true,"currentLaunch":""}`,
		`{"name":"Game","shortcut":true,"currentLaunch":"","mode":"linuwux-runtime"}`,
		`{"name":"Game","shortcut":true,"currentLaunch":"","mode":"artitux-runtime"}`,
		`{"name":"Game","shortcut":true,"currentLaunch":"","mode":"unknown"}`,
	} {
		response := perform(service.Handler(), http.MethodPost, "/v1/games/10/enable", body)
		if response.Code != http.StatusConflict {
			t.Fatalf("unavailable mode returned %d: %s", response.Code, response.Body.String())
		}
		if _, ok := store.Game("10"); ok {
			t.Fatal("unavailable mode was persisted")
		}
	}
}

func TestRuntimeParamsAreSavedOnlyOnSuccessfulEnable(t *testing.T) {
	service, _, store, _ := newTestService(t)
	service.options.Inspector.Runtime = availableTestRuntimes()
	original := `MANGOHUD=1 gamescope -f -- %command%`
	response := perform(service.Handler(), http.MethodPost, "/v1/games/10/enable", `{"name":"Game","shortcut":true,"currentLaunch":"MANGOHUD=1 gamescope -f -- %command%","mode":"linuwux-runtime","params":[{"name":"PROTON_AVX","value":1},{"name":"LINUWUX_SYSCALL_HACK","value":1}]}`)
	if response.Code != http.StatusOK {
		t.Fatalf("enable returned %d: %s", response.Code, response.Body.String())
	}
	game, _ := store.Game("10")
	if len(game.Params) != 2 || game.Params[0] != (model.RuntimeParam{Name: "PROTON_AVX", Value: 1}) ||
		game.OriginalLaunch != original || !strings.HasPrefix(game.ManagedLaunch, "MANGOHUD=1 PROTON_AVX=1 LINUWUX_SYSCALL_HACK=1 ") {
		t.Fatalf("managed game = %+v", game)
	}
	for _, body := range []string{
		`{"name":"Game","mode":"linuwux-runtime","params":[{"name":"LINUWUX_DEBUG","value":1}]}`,
		`{"name":"Game","mode":"proton","params":[{"name":"PROTON_AVX","value":1}]}`,
		`{"name":"Game","mode":"artitux-runtime","params":[{"name":"ARTITUX_CPU_CAP","value":2}]}`,
		`{"name":"Game","mode":"artitux-runtime","params":[{"name":"ARTITUX_UMIP","value":0}]}`,
	} {
		response := perform(service.Handler(), http.MethodPost, "/v1/games/11/enable", body)
		if response.Code != http.StatusConflict {
			t.Fatalf("invalid params returned %d: %s", response.Code, response.Body.String())
		}
		if _, exists := store.Game("11"); exists {
			t.Fatal("invalid params were persisted")
		}
	}

	for _, param := range []string{
		`{"name":"ARTITUX_CPU_CAP"}`,
		`{"name":"ARTITUX_CPU_CAP","value":null}`,
		`{"name":"ARTITUX_CPU_CAP","value":"0"}`,
	} {
		body := `{"name":"Game","mode":"artitux-runtime","params":[` + param + `]}`
		invalid := perform(service.Handler(), http.MethodPost, "/v1/games/11/enable", body)
		if invalid.Code != http.StatusBadRequest {
			t.Fatalf("malformed param returned %d: %s", invalid.Code, invalid.Body.String())
		}
		if _, exists := store.Game("11"); exists {
			t.Fatal("malformed param was persisted")
		}
	}

	manual := perform(service.Handler(), http.MethodPost, "/v1/games/11/enable", `{"name":"Game","mode":"linuwux-runtime","currentLaunch":"PROTON_AVX=0 LINUWUX_DEBUG=1 %command%","params":[{"name":"PROTON_AVX","value":1}]}`)
	if manual.Code != http.StatusOK {
		t.Fatalf("enable with manual options returned %d: %s", manual.Code, manual.Body.String())
	}
	game, _ = store.Game("11")
	if !strings.HasPrefix(game.ManagedLaunch, "PROTON_AVX=0 LINUWUX_DEBUG=1 ") || strings.Contains(game.ManagedLaunch, "PROTON_AVX=1") {
		t.Fatalf("manual assignments were overridden: %q", game.ManagedLaunch)
	}
}

func TestDisableAndRestoreSurviveMissingRuntime(t *testing.T) {
	service, _, store, _ := newTestService(t)
	service.options.Inspector.Runtime = availableTestRuntimes()
	enabled := perform(service.Handler(), http.MethodPost, "/v1/games/10/enable", `{"name":"Game","shortcut":true,"currentLaunch":"%command%","mode":"artitux-runtime"}`)
	if enabled.Code != http.StatusOK {
		t.Fatalf("enable returned %d: %s", enabled.Code, enabled.Body.String())
	}

	service.options.Inspector.Runtime = &testRuntimeInspector{statuses: map[model.LaunchMode]model.RuntimeStatus{
		model.ModeLinUwUxRuntime: {State: model.RuntimeStateAbsent},
		model.ModeArtituxRuntime: {State: model.RuntimeStateAbsent},
	}}
	disabled := perform(service.Handler(), http.MethodPost, "/v1/games/10/disable", `{}`)
	if disabled.Code != http.StatusNoContent {
		t.Fatalf("disable returned %d: %s", disabled.Code, disabled.Body.String())
	}
	if _, ok := store.Game("10"); ok {
		t.Fatal("managed record remained after disable")
	}
}
