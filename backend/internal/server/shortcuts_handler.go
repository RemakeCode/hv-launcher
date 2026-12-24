package server

import (
	"errors"
	"net/http"
	"strings"

	"hv-launcher/internal/model"
	"hv-launcher/internal/shortcuts"

	"github.com/go-chi/chi/v5"
)

func (s *Service) configuration(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.options.Config.Snapshot())
}

func (s *Service) enableGame(w http.ResponseWriter, r *http.Request) {
	appID, ok := validAppID(chi.URLParam(r, "appID"))
	if !ok {
		writeError(w, http.StatusBadRequest, errors.New("invalid App ID"))
		return
	}

	var request model.ManageGameRequest
	if !decodeStrict(w, r, &request) {
		return
	}

	request.Name = strings.TrimSpace(request.Name)
	if request.Name == "" || len(request.Name) > 256 {
		writeError(w, http.StatusBadRequest, errors.New("game name must be between 1 and 256 characters"))
		return
	}

	var params []model.RuntimeParam
	for _, param := range request.Params {
		if param.Value == nil {
			writeError(w, http.StatusBadRequest, errors.New("runtime parameter value is required"))
			return
		}
		params = append(params, model.RuntimeParam{Name: param.Name, Value: *param.Value})
	}

	mode, runtimeExecutablePath, err := s.options.Inspector.ResolveMode(request.Mode)
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}

	selection := shortcuts.LaunchSelection{
		Mode:                  mode,
		RuntimeExecutablePath: runtimeExecutablePath,
		Params:                params,
	}
	managed, err := s.options.Shortcuts.Enable(appID, request.Name, request.Shortcut, request.CurrentLaunch, selection)
	if err != nil {
		s.options.Logger.Error("failed to enable shortcut management", "app_id", appID, "name", request.Name, "error", err)
		writeError(w, http.StatusConflict, err)
		return
	}
	s.options.Logger.Info("shortcut management enabled", "app_id", appID, "name", request.Name)
	writeJSON(w, http.StatusOK, manageResponse(managed))
}

func manageResponse(game model.ManagedGame) model.ManageGameResponse {
	return model.ManageGameResponse{
		AppID: game.AppID, ManagedLaunch: game.ManagedLaunch, WrapperPath: game.WrapperPath, Mode: game.Mode,
	}
}

func (s *Service) disableGame(w http.ResponseWriter, r *http.Request) {
	appID, ok := validAppID(chi.URLParam(r, "appID"))
	if !ok {
		writeError(w, http.StatusBadRequest, errors.New("invalid App ID"))
		return
	}

	var request struct{}
	if !decodeStrict(w, r, &request) {
		return
	}

	if err := s.options.Shortcuts.Disable(appID); err != nil {
		s.options.Logger.Error("failed to disable shortcut management", "app_id", appID, "error", err)
		writeError(w, http.StatusNotFound, err)
		return
	}

	s.options.Logger.Info("shortcut management disabled", "app_id", appID)
	w.WriteHeader(http.StatusNoContent)
}
