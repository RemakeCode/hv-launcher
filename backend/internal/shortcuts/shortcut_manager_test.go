package shortcuts

import (
	"path/filepath"
	"strings"
	"testing"

	"hv-launcher/internal/config"
	"hv-launcher/internal/model"
)

func TestLaunchOptionsPreservesLaunchForms(t *testing.T) {
	wrapper := "/home/deck/.local/share/hv game/wrapper"
	prefix := `'` + wrapper + `' run --app-id '42' -- %command%`
	tests := []struct {
		name     string
		original string
		expected string
	}{
		{"empty", "", prefix},
		{"arguments only", "run com.heroicgameslauncher.hgl heroic://game", prefix + " run com.heroicgameslauncher.hgl heroic://game"},
		{"heroic launcher", `heroic launch legendary-game`, prefix + ` heroic launch legendary-game`},
		{"flatpak heroic", `run --branch=stable --arch=x86_64 --command=heroic com.heroicgameslauncher.hgl heroic://launch/game`, prefix + ` run --branch=stable --arch=x86_64 --command=heroic com.heroicgameslauncher.hgl heroic://launch/game`},
		{"lutris", `lutris lutris:rungame/game`, prefix + ` lutris lutris:rungame/game`},
		{"flatpak lutris", `run net.lutris.Lutris lutris:rungameid/42`, prefix + ` run net.lutris.Lutris lutris:rungameid/42`},
		{"command token", "%command% --foo", prefix + " --foo"},
		{"environment prefix", "MANGOHUD=1 %command% --foo", "MANGOHUD=1 " + prefix + " --foo"},
		{"quoted arguments", `%command% --name "My Game"`, prefix + ` --name "My Game"`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			actual, err := (&ShortcutManager{HVLauncherExecPath: wrapper}).composeLaunchOptions(test.original, "42", LaunchSelection{Mode: model.ModeProton})
			if err != nil {
				t.Fatal(err)
			}
			if actual != test.expected {
				t.Fatalf("\ngot:  %s\nwant: %s", actual, test.expected)
			}
		})
	}
}

func TestLaunchOptionsAdoptExistingWrapper(t *testing.T) {
	manager := &ShortcutManager{HVLauncherExecPath: "/plugin path/bin/hv-launcher"}
	for _, selection := range []LaunchSelection{
		{Mode: model.ModeProton},
		{Mode: model.ModeArtituxRuntime, RuntimeExecutablePath: "/home/deck/.local/bin/artitux"},
	} {
		t.Run(string(selection.Mode), func(t *testing.T) {
			launch, err := manager.composeLaunchOptions("FOO=1 %command% --flag", "42", selection)
			if err != nil {
				t.Fatal(err)
			}

			adopted, err := manager.composeLaunchOptions(launch, "42", selection)
			if err != nil || adopted != launch {
				t.Fatalf("expected unchanged launch options, got %q, %v", adopted, err)
			}
			if _, err := manager.composeLaunchOptions(launch, "43", selection); err == nil {
				t.Fatal("accepted wrapper for another shortcut")
			}
			if _, err := manager.composeLaunchOptions(launch+" "+launch, "42", selection); err == nil {
				t.Fatal("accepted duplicate wrappers")
			}
		})
	}
}

func TestRuntimeLaunchOptionsKeepsHVLauncherOutermost(t *testing.T) {
	wrapper := "/home/deck/homebrew/plugins/hv-launcher/bin/hv-launcher"
	runtime := "/home/deck/.local/bin/linuwux"
	prefix := `'` + wrapper + `' run --app-id '42' -- '` + runtime + `' `
	tests := []struct {
		name     string
		original string
		expected string
	}{
		{"standard", "%command%", prefix + "%command%"},
		{"gamescope", "PROTON_AVX=1 gamescope -f -- %command% --foo", "PROTON_AVX=1 " + prefix + "gamescope -f -- %command% --foo"},
		{"empty", "", prefix + "%command%"},
		{"arguments", "%command% --foo", prefix + "%command% --foo"},
		{"environment", "MANGOHUD=1 %command% --foo", "MANGOHUD=1 " + prefix + "%command% --foo"},
		{"mangohud", "mangohud %command%", prefix + "mangohud %command%"},
		{"environment and mangohud", "MANGOHUD=1 mangohud %command%", "MANGOHUD=1 " + prefix + "mangohud %command%"},
		{"quoted environment and mangohud", `MANGOHUD_CONFIG="fps_limit=60 30" mangohud %command%`, `MANGOHUD_CONFIG="fps_limit=60 30" ` + prefix + "mangohud %command%"},
		{"lutris shortcut", "lutris:rungameid/2", prefix + "%command% lutris:rungameid/2"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			actual, err := (&ShortcutManager{HVLauncherExecPath: wrapper}).composeLaunchOptions(test.original, "42", LaunchSelection{Mode: model.ModeLinUwUxRuntime, RuntimeExecutablePath: runtime})
			if err != nil {
				t.Fatal(err)
			}
			if actual != test.expected {
				t.Fatalf("\ngot:  %s\nwant: %s", actual, test.expected)
			}
		})
	}
}

func TestArtituxLaunchOptionsKeepsHVLauncherOutermost(t *testing.T) {
	wrapper := "/home/deck/homebrew/plugins/hv-launcher/bin/hv-launcher"
	runtime := "/home/deck/.local/bin/artitux"
	prefix := `'` + wrapper + `' run --app-id '42' -- '` + runtime + `' `
	tests := []struct {
		name     string
		original string
		expected string
	}{
		{"standard", "%command%", prefix + "%command%"},
		{"gamescope", "FOO=1 gamescope -f -- %command% --foo", "FOO=1 " + prefix + "gamescope -f -- %command% --foo"},
		{"empty", "", prefix + "%command%"},
		{"arguments", "%command% --foo", prefix + "%command% --foo"},
		{"environment", "MANGOHUD=1 %command% --foo", "MANGOHUD=1 " + prefix + "%command% --foo"},
		{"mangohud", "mangohud %command%", prefix + "mangohud %command%"},
		{"lutris shortcut", "lutris:rungameid/2", prefix + "%command% lutris:rungameid/2"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			actual, err := (&ShortcutManager{HVLauncherExecPath: wrapper}).composeLaunchOptions(test.original, "42", LaunchSelection{Mode: model.ModeArtituxRuntime, RuntimeExecutablePath: runtime})
			if err != nil {
				t.Fatal(err)
			}
			if actual != test.expected {
				t.Fatalf("\ngot:  %s\nwant: %s", actual, test.expected)
			}
		})
	}
}

func TestRuntimeLaunchOptionsRequiresAbsoluteRuntime(t *testing.T) {
	if _, err := (&ShortcutManager{HVLauncherExecPath: "/wrapper"}).composeLaunchOptions("%command%", "42", LaunchSelection{Mode: model.ModeLinUwUxRuntime, RuntimeExecutablePath: "linuwux"}); err == nil {
		t.Fatal("relative runtime path was accepted")
	}
	if _, err := (&ShortcutManager{HVLauncherExecPath: "/wrapper"}).composeLaunchOptions("%command%", "42", LaunchSelection{Mode: model.ModeArtituxRuntime, RuntimeExecutablePath: "artitux"}); err == nil {
		t.Fatal("relative Artitux path was accepted")
	}
}

func TestRuntimeParamsLaunchComposition(t *testing.T) {
	prefix := `'/wrapper' run --app-id '42' -- '/runtime' `
	for _, test := range []struct {
		name, original, want string
		params               []model.RuntimeParam
	}{
		{"multiple params before gamescope", `MANGOHUD=1 gamescope -f -- %command%`, `MANGOHUD=1 PROTON_AVX=1 LINUWUX_SYSCALL_HACK=1 ` + prefix + `gamescope -f -- %command%`, []model.RuntimeParam{{Name: "PROTON_AVX", Value: 1}, {Name: "LINUWUX_SYSCALL_HACK", Value: 1}}},
		{"existing selected assignment", `PROTON_AVX='1' %command%`, `PROTON_AVX='1' ` + prefix + `%command%`, []model.RuntimeParam{{Name: "PROTON_AVX", Value: 1}}},
		{"manual params without selection", `LINUWUX_LEGACY_PROFILE=1 %command%`, `LINUWUX_LEGACY_PROFILE=1 ` + prefix + `%command%`, nil},
		{"manual assignment takes precedence", `PROTON_AVX=0 %command%`, `PROTON_AVX=0 ` + prefix + `%command%`, []model.RuntimeParam{{Name: "PROTON_AVX", Value: 1}}},
		{"manual duplicate assignments are preserved", `PROTON_AVX=0 PROTON_AVX=1 %command%`, `PROTON_AVX=0 PROTON_AVX=1 ` + prefix + `%command%`, []model.RuntimeParam{{Name: "PROTON_AVX", Value: 1}}},
		{"manual parameter outside the catalog", `LINUWUX_DEBUG=1 %command%`, `LINUWUX_DEBUG=1 PROTON_AVX=1 ` + prefix + `%command%`, []model.RuntimeParam{{Name: "PROTON_AVX", Value: 1}}},
		{"shortcut arguments", `lutris:rungameid/2`, `LINUWUX_WIN32U_FREE_GUARD=1 ` + prefix + `%command% lutris:rungameid/2`, []model.RuntimeParam{{Name: "LINUWUX_WIN32U_FREE_GUARD", Value: 1}}},
		{"quoted existing environment", `MANGOHUD_CONFIG="fps_limit=60 30" %command%`, `MANGOHUD_CONFIG="fps_limit=60 30" LINUWUX_LEGACY_PROFILE=1 ` + prefix + `%command%`, []model.RuntimeParam{{Name: "LINUWUX_LEGACY_PROFILE", Value: 1}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := (&ShortcutManager{HVLauncherExecPath: "/wrapper"}).composeLaunchOptions(test.original, "42", LaunchSelection{Mode: model.ModeLinUwUxRuntime, RuntimeExecutablePath: "/runtime", Params: test.params})
			if err != nil || got != test.want {
				t.Fatalf("got %q, %v; want %q", got, err, test.want)
			}
		})
	}

	params := []model.RuntimeParam{{Name: "PROTON_AVX; echo injected", Value: 1}}
	if _, err := (&ShortcutManager{HVLauncherExecPath: "/wrapper"}).composeLaunchOptions("%command%", "42", LaunchSelection{Mode: model.ModeLinUwUxRuntime, RuntimeExecutablePath: "/runtime", Params: params}); err == nil {
		t.Fatal("invalid environment name was accepted")
	}
}

func TestArtituxParamsLaunchComposition(t *testing.T) {
	prefix := `'/wrapper' run --app-id '42' -- '/artitux' `
	tests := []struct {
		name, original, want string
		params               []model.RuntimeParam
	}{
		{
			name: "numeric params before Gamescope", original: `FOO=1 gamescope -f -- %command%`,
			want:   `FOO=1 ARTITUX_CPU_CAP=0 ARTITUX_WIN32U_FREE_GUARD=1 ` + prefix + `gamescope -f -- %command%`,
			params: []model.RuntimeParam{{Name: "ARTITUX_CPU_CAP", Value: 0}, {Name: "ARTITUX_WIN32U_FREE_GUARD", Value: 1}},
		},
		{
			name: "manual quoted log path", original: `ARTITUX_LOG='/tmp/artitux log.log' %command%`,
			want:   `ARTITUX_LOG='/tmp/artitux log.log' ARTITUX_CPU_CAP=0 ` + prefix + `%command%`,
			params: []model.RuntimeParam{{Name: "ARTITUX_CPU_CAP", Value: 0}},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := (&ShortcutManager{HVLauncherExecPath: "/wrapper"}).composeLaunchOptions(test.original, "42", LaunchSelection{Mode: model.ModeArtituxRuntime, RuntimeExecutablePath: "/artitux", Params: test.params})
			if err != nil || got != test.want {
				t.Fatalf("got %q, %v; want %q", got, err, test.want)
			}
		})
	}
}

func TestProtonLaunchIgnoresRuntimePath(t *testing.T) {
	got, err := (&ShortcutManager{HVLauncherExecPath: "/wrapper"}).composeLaunchOptions("%command%", "42", LaunchSelection{Mode: model.ModeProton, RuntimeExecutablePath: "relative"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, `'/wrapper' run --app-id '42' -- %command%`) {
		t.Fatalf("Proton launch = %q", got)
	}
}

func TestShortcutManagerDisablesManagement(t *testing.T) {
	store, err := config.Open(filepath.Join(t.TempDir(), "settings"))
	if err != nil {
		t.Fatal(err)
	}
	shortcutManager := &ShortcutManager{Store: store, HVLauncherExecPath: "/home/deck/homebrew/plugins/hv-launcher/bin/hv-launcher"}
	game, err := shortcutManager.Enable("42", "Heroic", true, `FOO=1 %command% "arg"`, LaunchSelection{Mode: model.ModeProton})
	if err != nil {
		t.Fatal(err)
	}
	if game.ManagedLaunch == "" {
		t.Fatal("managed launch value is empty")
	}
	if err := shortcutManager.Disable("42"); err != nil {
		t.Fatal(err)
	}
	if _, exists := store.Game("42"); exists {
		t.Fatal("disabled management record remains")
	}
}
