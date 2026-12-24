package shortcuts

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"hv-launcher/internal/config"
	"hv-launcher/internal/model"
)

// ShortcutManager composes launch options and persists managed shortcut settings.
type ShortcutManager struct {
	Store              *config.Store
	HVLauncherExecPath string
}

// LaunchSelection holds the selected mode and its resolved runtime settings.
type LaunchSelection struct {
	Mode                  model.LaunchMode
	RuntimeExecutablePath string
	Params                []model.RuntimeParam
}

func (m *ShortcutManager) Enable(appID, name string, shortcut bool, originalLaunchOptions string, selection LaunchSelection) (model.ManagedGame, error) {
	if _, exists := m.Store.Game(appID); exists {
		return model.ManagedGame{}, fmt.Errorf("app ID %s is already managed", appID)
	}

	managed, err := m.composeLaunchOptions(originalLaunchOptions, appID, selection)
	if err != nil {
		return model.ManagedGame{}, err
	}

	game := model.ManagedGame{
		AppID: appID, Name: name, Shortcut: shortcut, OriginalLaunch: originalLaunchOptions,
		ManagedLaunch: managed, WrapperPath: m.HVLauncherExecPath, Mode: selection.Mode, Params: selection.Params,
	}
	if err := m.Store.PutGame(game); err != nil {
		return model.ManagedGame{}, err
	}

	return game, nil
}

func (m *ShortcutManager) Disable(appID string) error {
	_, exists := m.Store.Game(appID)
	if !exists {
		return fmt.Errorf("App ID %s is not managed", appID)
	}

	if err := m.Store.DeleteGame(appID); err != nil {
		return err
	}

	return nil
}

func (m *ShortcutManager) composeLaunchOptions(originalLaunchOptions, appID string, selection LaunchSelection) (string, error) {
	if m.HVLauncherExecPath == "" || appID == "" {
		return "", errors.New("HV Launcher executable and App ID are required")
	}
	mode := selection.Mode
	if !mode.Valid() {
		return "", fmt.Errorf("invalid launch mode %q", mode)
	}

	usesRuntime := mode == model.ModeLinUwUxRuntime || mode == model.ModeArtituxRuntime
	if usesRuntime && !filepath.IsAbs(selection.RuntimeExecutablePath) {
		return "", errors.New("runtime mode requires an absolute wrapper path")
	}
	hasLauncher, err := m.checkExistingLauncher(originalLaunchOptions, appID, selection)
	if err != nil {
		return "", err
	}
	if hasLauncher {
		return originalLaunchOptions, nil
	}

	launcher := shellQuote(m.HVLauncherExecPath) + " run --app-id " + shellQuote(appID) + " --"
	if !usesRuntime {
		launch := launcher + " %command%"
		if strings.Contains(originalLaunchOptions, "%command%") {
			return strings.ReplaceAll(originalLaunchOptions, "%command%", launch), nil
		}
		if strings.TrimSpace(originalLaunchOptions) == "" {
			return launch, nil
		}
		return launch + " " + originalLaunchOptions, nil
	}

	environment, command, assignedNames := splitLeadingEnvAssignments(originalLaunchOptions)
	if environment != "" && !strings.HasSuffix(environment, " ") && !strings.HasSuffix(environment, "\t") {
		environment += " "
	}
	for _, param := range selection.Params {
		if !validEnvironmentName(param.Name) {
			return "", fmt.Errorf("invalid environment name %q", param.Name)
		}
		if !assignedNames[param.Name] {
			environment += param.Name + "=" + strconv.Itoa(param.Value) + " "
			assignedNames[param.Name] = true
		}
	}

	launch := environment + launcher + " " + shellQuote(selection.RuntimeExecutablePath)
	command = strings.TrimSpace(command)
	if !strings.Contains(command, "%command%") {
		launch += " %command%"
	}
	if command == "" {
		return launch, nil
	}

	return launch + " " + command, nil
}

func (m *ShortcutManager) checkExistingLauncher(options, appID string, selection LaunchSelection) (bool, error) {
	var tokens []string
	for remaining := strings.TrimSpace(options); remaining != ""; {
		end := shellTokenEnd(remaining, 0)
		tokens = append(tokens, remaining[:end])
		remaining = strings.TrimSpace(remaining[end:])
	}

	found := false
	for index, token := range tokens {
		if index+1 >= len(tokens) || tokens[index+1] != "run" {
			continue
		}

		path := strings.Trim(token, "'\"")
		currentExecutable := token == shellQuote(m.HVLauncherExecPath) || path == m.HVLauncherExecPath
		if !currentExecutable && filepath.Base(path) != "hv-launcher" {
			continue
		}
		if found {
			return false, errors.New("launch options contain more than one HV Launcher command")
		}
		if !currentExecutable {
			return false, errors.New("launch options point to a different HV Launcher executable")
		}
		if index+5 >= len(tokens) || tokens[index+2] != "--app-id" || tokens[index+4] != "--" {
			return false, errors.New("launch options contain an incomplete HV Launcher command")
		}
		if tokens[index+3] != appID && tokens[index+3] != shellQuote(appID) && tokens[index+3] != strconv.Quote(appID) {
			return false, errors.New("launch options contain an HV Launcher command for a different shortcut")
		}

		child := tokens[index+5]
		if selection.Mode == model.ModeProton {
			switch filepath.Base(strings.Trim(child, "'\"")) {
			case "linuwux", "artitux":
				return false, errors.New("existing HV Launcher command uses a different launch method")
			}
		} else if child != shellQuote(selection.RuntimeExecutablePath) &&
			strings.Trim(child, "'\"") != selection.RuntimeExecutablePath {
			return false, errors.New("existing HV Launcher command uses a different launch method")
		}

		found = true
	}

	return found, nil
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

func splitLeadingEnvAssignments(value string) (string, string, map[string]bool) {
	assignedNames := make(map[string]bool)
	prefixLength := len(value) - len(strings.TrimLeft(value, " \t"))
	offset := prefixLength
	for offset < len(value) {
		tokenEnd := shellTokenEnd(value, offset)
		name, _, assignment := strings.Cut(value[offset:tokenEnd], "=")
		if !assignment || !validEnvironmentName(name) {
			break
		}
		assignedNames[name] = true
		offset = tokenEnd
		for offset < len(value) && (value[offset] == ' ' || value[offset] == '\t') {
			offset++
		}
		prefixLength = offset
	}

	return value[:prefixLength], value[prefixLength:], assignedNames
}

func shellTokenEnd(value string, start int) int {
	var quote byte
	escaped := false
	for index := start; index < len(value); index++ {
		character := value[index]
		if escaped {
			escaped = false
			continue
		}
		if character == '\\' && quote != '\'' {
			escaped = true
			continue
		}
		if quote != 0 {
			if character == quote {
				quote = 0
			}
			continue
		}
		if character == '\'' || character == '"' {
			quote = character
			continue
		}
		if character == ' ' || character == '\t' {
			return index
		}
	}
	return len(value)
}

func validEnvironmentName(value string) bool {
	if value == "" {
		return false
	}
	for index, character := range value {
		if character == '_' || character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' || index > 0 && character >= '0' && character <= '9' {
			continue
		}
		return false
	}
	return true
}
