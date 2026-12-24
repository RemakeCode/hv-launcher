package runtimes

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"hv-launcher/internal/model"
)

// Inspector checks externally installed runtime wrappers without executing their
// wrappers, making network requests, or mutating the filesystem.
type Inspector struct {
	UserHome string
}

func NewInspector(userHome string) (*Inspector, error) {
	if userHome == "" || !filepath.IsAbs(userHome) {
		return nil, errors.New("Decky user home must be an absolute path")
	}

	return &Inspector{UserHome: filepath.Clean(userHome)}, nil
}

func (i *Inspector) Inspect(mode model.LaunchMode) model.RuntimeStatus {
	switch mode {
	case model.ModeLinUwUxRuntime:
		return inspectRuntime(filepath.Join(i.UserHome, ".local/bin/linuwux"))
	case model.ModeArtituxRuntime:
		return inspectRuntime(filepath.Join(i.UserHome, ".local/bin/artitux"))
	default:
		return model.RuntimeStatus{State: model.RuntimeStateAbsent}
	}
}

func inspectRuntime(runtimeExecutablePath string) model.RuntimeStatus {
	status := model.RuntimeStatus{Path: runtimeExecutablePath}
	name := filepath.Base(runtimeExecutablePath)

	wrapper, err := os.Stat(runtimeExecutablePath)
	switch {
	case errors.Is(err, os.ErrNotExist):
		status.State = model.RuntimeStateAbsent
		status.Detail = "Missing " + name + " executable. Follow the upstream installation instructions, then refresh."
	case err == nil && wrapper.Mode().IsRegular() && wrapper.Mode().Perm()&0111 != 0 && wrapper.Size() > 0:
		status.State = model.RuntimeStateAvailable
		status.Detail = "Detected " + name + " executable"
	default:
		status.State = model.RuntimeStateInvalid
		status.Detail = "The " + name + " executable is unusable. Follow upstream installation instructions."
	}

	return status
}

var allowedParamValuesByMode = map[model.LaunchMode]map[string]int{
	model.ModeLinUwUxRuntime: {
		"PROTON_AVX":                1,
		"LINUWUX_SYSCALL_HACK":      1,
		"LINUWUX_LEGACY_PROFILE":    1,
		"LINUWUX_WIN32U_FREE_GUARD": 1,
	},
	model.ModeArtituxRuntime: {
		"ARTITUX_CPU_CAP":           0,
		"ARTITUX_STEAM_IDS":         0,
		"ARTITUX_WIN32U_FREE_GUARD": 1,
	},
}

func ValidateParams(mode model.LaunchMode, params []model.RuntimeParam) error {
	if !mode.Valid() {
		return fmt.Errorf("invalid launch mode %q", mode)
	}
	if len(params) == 0 {
		return nil
	}

	allowedValues, ok := allowedParamValuesByMode[mode]
	if !ok {
		return fmt.Errorf("%s does not accept parameters", mode)
	}

	seen := make(map[string]bool, len(params))
	for _, param := range params {
		allowedValue, ok := allowedValues[param.Name]
		if !ok {
			return fmt.Errorf("unsupported %s param %q", mode, param.Name)
		}
		if seen[param.Name] {
			return fmt.Errorf("duplicate %s param %q", mode, param.Name)
		}
		if param.Value != allowedValue {
			return fmt.Errorf("unsupported value %d for %s param %q", param.Value, mode, param.Name)
		}

		seen[param.Name] = true
	}

	return nil
}
