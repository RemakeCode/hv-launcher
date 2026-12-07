package config

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"hv-launcher/internal/model"
)

func TestStorePersistsAtomically(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"version":1,"games":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.PutGame(model.ManagedGame{AppID: "10", Mode: model.ModeProton, Name: "Game"}); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if game, ok := reopened.Game("10"); !ok || game.Name != "Game" {
		t.Fatalf("persisted game missing: %+v, %v", game, ok)
	}
	if _, err := os.Stat(filepath.Join(dir, "config.json.tmp")); !os.IsNotExist(err) {
		t.Fatalf("temporary config remains: %v", err)
	}
}

func TestDataDirUsesXDGOrUserHome(t *testing.T) {
	if actual, err := DataDir("/home/deck", ""); err != nil || actual != "/home/deck/.local/share/hv-launcher" {
		t.Fatalf("default data directory = %q, %v", actual, err)
	}
	if actual, err := DataDir("/home/deck", "/data"); err != nil || actual != "/data/hv-launcher" {
		t.Fatalf("XDG data directory = %q, %v", actual, err)
	}
	if _, err := DataDir("/home/deck", "relative"); err == nil {
		t.Fatal("relative XDG_DATA_HOME was accepted")
	}
}

func TestStoreRollsBackMemoryWhenPersistenceFails(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	original := model.ManagedGame{AppID: "10", Mode: model.ModeProton, Name: "Original"}
	if err := store.PutGame(original); err != nil {
		t.Fatal(err)
	}
	store.path = filepath.Join(t.TempDir(), "missing", "config.json")

	if err := store.PutGame(model.ManagedGame{AppID: "20", Mode: model.ModeProton, Name: "New"}); err == nil {
		t.Fatal("put unexpectedly succeeded")
	}
	if _, ok := store.Game("20"); ok {
		t.Fatal("failed put remained in memory")
	}
	if err := store.PutGame(model.ManagedGame{AppID: "10", Mode: model.ModeProton, Name: "Changed"}); err == nil {
		t.Fatal("replacement unexpectedly succeeded")
	}
	if game, _ := store.Game("10"); !reflect.DeepEqual(game, original) {
		t.Fatalf("failed replacement was not rolled back: %+v", game)
	}
	if err := store.DeleteGame("10"); err == nil {
		t.Fatal("delete unexpectedly succeeded")
	}
	if game, ok := store.Game("10"); !ok || !reflect.DeepEqual(game, original) {
		t.Fatalf("failed delete was not rolled back: %+v, %v", game, ok)
	}
}

func TestOptionalModesRemainAbsentUntilExplicitlySaved(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	original := []byte("{\n  \"version\": 1,\n  \"games\": {\n    \"10\": {\"appId\": \"10\", \"name\": \"Legacy\"}\n  }\n}\n")
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}

	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	game, ok := store.Game("10")
	if !ok || game.Mode != "" || len(game.Params) != 0 {
		t.Fatalf("unexpected legacy entry: %+v", game)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, original) {
		t.Fatalf("opening a released configuration rewrote it:\n%s", after)
	}

	game.Mode = model.ModeLinUwUxRuntime
	game.Params = []model.RuntimeParam{
		{Name: "PROTON_AVX", Value: 1},
		{Name: "LINUWUX_LEGACY_PROFILE", Value: 1},
	}
	if err := store.PutGame(game); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if saved, _ := reopened.Game("10"); saved.Mode != model.ModeLinUwUxRuntime || !reflect.DeepEqual(saved.Params, game.Params) {
		t.Fatalf("saved game = %+v", saved)
	}
	if version := reopened.Snapshot().Version; version != 1 {
		t.Fatalf("saved configuration version = %d, want 1", version)
	}
}

func TestLoadPreservesSavedParamsOutsideTheCatalog(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	original := []byte(`{"version":1,"games":{"10":{"appId":"10","mode":"artitux-runtime","params":[{"name":"ARTITUX_XCR0"},{"name":"ARTITUX_CPU_CAP","value":2}]}}}`)
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	game, ok := store.Game("10")
	wantParams := []model.RuntimeParam{
		{Name: "ARTITUX_XCR0", Value: 0},
		{Name: "ARTITUX_CPU_CAP", Value: 2},
	}
	if !ok || game.Mode != model.ModeArtituxRuntime || !reflect.DeepEqual(game.Params, wantParams) {
		t.Fatalf("saved game = %+v", game)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, original) {
		t.Fatal("opening the configuration rewrote it")
	}
}

func TestPutGameRejectsInvalidModesAndParams(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.PutGame(model.ManagedGame{AppID: "10", Mode: "invalid"}); err == nil {
		t.Fatal("invalid game mode was persisted")
	}
	if err := store.PutGame(model.ManagedGame{AppID: "10", Params: []model.RuntimeParam{{Name: "PROTON_AVX", Value: 1}}}); err == nil {
		t.Fatal("Proton params were persisted")
	}
}

func TestMalformedDocumentsAreRejectedWhenLoading(t *testing.T) {
	for _, document := range []string{
		`{"games":{}}`,
		`{"version":0,"games":{}}`,
		`{"version":1}`,
		`{"version":1,"games":null}`,
		`{"version":1,"games":{"10":{"appId":"10","mode":"linuwux-runtime","params":["PROTON_AVX"]}}}`,
	} {
		t.Run(document, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.json")
			original := []byte(document)
			if err := os.WriteFile(path, original, 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Open(dir); err == nil {
				t.Fatal("malformed configuration was accepted")
			}
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(after, original) {
				t.Fatal("malformed configuration was rewritten")
			}
		})
	}
}

func TestNewerConfigurationIsRejected(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	document := []byte(`{"version":2,"games":{}}`)
	if err := os.WriteFile(path, document, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir); err == nil || !strings.Contains(err.Error(), "not supported") {
		t.Fatalf("newer configuration returned %v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, document) {
		t.Fatal("newer configuration was rewritten")
	}
}
