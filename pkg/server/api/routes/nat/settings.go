package nat

import (
	"encoding/json"
	"io"
	"net/http"

	natpkg "github.com/ChevalRouting/routier/pkg/nftables/nat"
	appctx "github.com/ChevalRouting/routier/pkg/server/api/app"
	"github.com/ChevalRouting/routier/pkg/server/api/cfgstore"
	"github.com/ChevalRouting/routier/pkg/types"
	"github.com/rs/zerolog/log"
)

// @Summary Get NAT rules and NAT64 subnet settings
// @Tags nat
// @Produce json
// @Success 200 {object} types.Response[nat.Settings]
// @Security BearerAuth
// @Router /api/nat/config [get]
func GetSettings(w http.ResponseWriter, r *http.Request) {
	app := appctx.FromContext(r.Context())
	cfg, err := cfgstore.Read(app.ConfigPath, appctx.UsernameFromContext(r.Context()))
	if err != nil {
		types.Error(log.Logger, w, types.Wrap(http.StatusInternalServerError, err, "failed to read NAT settings"))
		return
	}

	settings := natpkg.ReadSettings(cfg)
	settings.NAT64Available = nat64Available(r.Context())
	types.OK(w, settings)
}

// @Summary Stage NAT rules and NAT64 subnet settings atomically
// @Tags nat
// @Accept json
// @Produce json
// @Param body body nat.Settings true "NAT configuration"
// @Success 200 {object} types.Response[types.StatusResponse]
// @Security BearerAuth
// @Router /api/nat/config [put]
func PutSettings(w http.ResponseWriter, r *http.Request) {
	app := appctx.FromContext(r.Context())
	username := appctx.UsernameFromContext(r.Context())
	cfg, err := cfgstore.Read(app.ConfigPath, username)
	if err != nil {
		types.Error(log.Logger, w, types.Wrap(http.StatusInternalServerError, err, "failed to read NAT settings"))
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, maxRequestBodySize))
	if err != nil {
		types.Err(http.StatusBadRequest, "failed to read request body").Write(w)
		return
	}

	var settings natpkg.Settings
	if err := json.Unmarshal(body, &settings); err != nil {
		types.Error(log.Logger, w, types.Errorf(http.StatusBadRequest, "invalid NAT settings: %v", err))
		return
	}

	natpkg.ApplySettings(cfg, settings)
	if appErr := cfgstore.ValidationError(cfg); appErr != nil {
		types.Error(log.Logger, w, appErr)
		return
	}

	if err := cfgstore.WriteStaging(app.ConfigPath, username, cfg); err != nil {
		types.Error(log.Logger, w, cfgstore.StagingError(err, "failed to stage NAT settings"))
		return
	}

	types.OK(w, types.StatusResponse{Status: "ok"})
}
