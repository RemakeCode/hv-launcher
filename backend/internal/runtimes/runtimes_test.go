package runtimes

import (
	"os"
	"path/filepath"
	"testing"

	"hv-launcher/internal/model"
)

func writeFile(t *testing.T, path string, mode os.FileMode, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(contents), mode); err != nil {
		t.Fatal(err)
	}
}

func TestValidateParamsCatalogs(t *testing.T) {
	linuwux := []model.RuntimeParam{
		{Name: "PROTON_AVX", Value: 1},
		{Name: "LINUWUX_SYSCALL_HACK", Value: 1},
		{Name: "LINUWUX_LEGACY_PROFILE", Value: 1},
		{Name: "LINUWUX_WIN32U_FREE_GUARD", Value: 1},
	}
	if err := ValidateParams(model.ModeLinUwUxRuntime, linuwux); err != nil {
		t.Fatalf("LinUwUx catalog rejected: %v", err)
	}

	if err := ValidateParams(model.ModeArtituxRuntime, []model.RuntimeParam{
		{Name: "ARTITUX_CPU_CAP", Value: 0},
		{Name: "ARTITUX_STEAM_IDS", Value: 0},
		{Name: "ARTITUX_WIN32U_FREE_GUARD", Value: 1},
	}); err != nil {
		t.Fatalf("Artitux catalog rejected: %v", err)
	}

	for _, test := range []struct {
		name   string
		mode   model.LaunchMode
		params []model.RuntimeParam
	}{
		{"unknown LinUwUx name", model.ModeLinUwUxRuntime, []model.RuntimeParam{{Name: "LINUWUX_DEBUG", Value: 1}}},
		{"LinUwUx non-unit value", model.ModeLinUwUxRuntime, []model.RuntimeParam{{Name: "PROTON_AVX", Value: 0}}},
		{"Artitux on LinUwUx", model.ModeLinUwUxRuntime, []model.RuntimeParam{{Name: "ARTITUX_CPU_CAP", Value: 0}}},
		{"LinUwUx on Artitux", model.ModeArtituxRuntime, []model.RuntimeParam{{Name: "PROTON_AVX", Value: 1}}},
		{"proton with params", model.ModeProton, []model.RuntimeParam{{Name: "PROTON_AVX", Value: 1}}},
		{"duplicate", model.ModeLinUwUxRuntime, []model.RuntimeParam{{Name: "PROTON_AVX", Value: 1}, {Name: "PROTON_AVX", Value: 1}}},
		{"disable-only set to one", model.ModeArtituxRuntime, []model.RuntimeParam{{Name: "ARTITUX_CPU_CAP", Value: 1}}},
		{"VBS mode override", model.ModeArtituxRuntime, []model.RuntimeParam{{Name: "ARTITUX_VBS20", Value: 1}}},
		{"XCR0 override", model.ModeArtituxRuntime, []model.RuntimeParam{{Name: "ARTITUX_XCR0", Value: 0}}},
		{"UMIP override", model.ModeArtituxRuntime, []model.RuntimeParam{{Name: "ARTITUX_UMIP", Value: 0}}},
		{"unknown Artitux name", model.ModeArtituxRuntime, []model.RuntimeParam{{Name: "ARTITUX_UNKNOWN", Value: 1}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := ValidateParams(test.mode, test.params); err == nil {
				t.Fatal("invalid params were accepted")
			}
		})
	}
}

func TestInspectDetectsValidLinUwUxRuntime(t *testing.T) {
	home := t.TempDir()
	wrapper := filepath.Join(home, ".local/bin/linuwux")
	writeFile(t, wrapper, 0o755, "wrapper")

	inspector := &Inspector{UserHome: home}
	status := inspector.Inspect(model.ModeLinUwUxRuntime)
	if status.State != model.RuntimeStateAvailable || status.Path != wrapper {
		t.Fatalf("LinUwUx status = %+v", status)
	}
}

func TestInspectDetectsValidArtituxRuntime(t *testing.T) {
	home := t.TempDir()
	wrapper := filepath.Join(home, ".local/bin/artitux")
	writeFile(t, wrapper, 0o755, "wrapper")

	status := (&Inspector{UserHome: home}).Inspect(model.ModeArtituxRuntime)
	if status.State != model.RuntimeStateAvailable || status.Path != wrapper {
		t.Fatalf("Artitux status = %+v", status)
	}
}

func TestInspectReportsAbsentArtituxRuntime(t *testing.T) {
	home := t.TempDir()

	status := (&Inspector{UserHome: home}).Inspect(model.ModeArtituxRuntime)
	if status.State != model.RuntimeStateAbsent || status.Path != filepath.Join(home, ".local/bin/artitux") {
		t.Fatalf("Artitux status = %+v", status)
	}
}

func TestInspectKeepsBrokenUserLocalArtituxWrapper(t *testing.T) {
	home := t.TempDir()
	local := filepath.Join(home, ".local/bin/artitux")
	writeFile(t, local, 0o644, "not executable")

	status := (&Inspector{UserHome: home}).Inspect(model.ModeArtituxRuntime)
	if status.State != model.RuntimeStateInvalid || status.Path != local {
		t.Fatalf("Artitux status = %+v", status)
	}
}
