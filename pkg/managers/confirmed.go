package managers

import (
	"encoding/json"
	"os"

	"github.com/rs/zerolog/log"
)

type confirmedConfig struct {
	Path   string `json:"path"`
	Config []byte `json:"config"`
}

var confirmedFile = "/var/lib/routier/confirmed.json"

func SetConfirmedFile(p string) func() {
	prev := confirmedFile
	confirmedFile = p
	return func() { confirmedFile = prev }
}

func saveConfirmed(path string) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return
	}

	raw, err := json.Marshal(confirmedConfig{Path: path, Config: data})
	if err != nil {
		return
	}

	if err := os.WriteFile(confirmedFile, raw, 0600); err != nil {
		log.Warn().Err(err).Msg("save confirmed config")
	}
}

func confirmedContent(path string) (string, bool) {
	raw, err := os.ReadFile(confirmedFile)
	if err != nil {
		return "", false
	}

	var c confirmedConfig
	if err := json.Unmarshal(raw, &c); err != nil || c.Path != path {
		return "", false
	}

	return string(c.Config), true
}
