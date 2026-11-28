package svc

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rs/zerolog/log"
)

var wireguardHeader = []byte("# routier:")

var wireguardDir = "/etc/wireguard"

var retiredWireguardDir = "/run/routier/wireguard"

func wireguardConfPath(name string) string {
	return filepath.Join(wireguardDir, name+".conf")
}

func wireguardConfExists(name string) bool {
	_, err := os.Stat(wireguardConfPath(name))
	return err == nil
}

func managedWireguardConfs() []string {
	return sortedNames(ReadManagedWireguardConfs())
}

func ReadManagedWireguardConfs() map[string]string {
	entries, err := filepath.Glob(filepath.Join(wireguardDir, "*.conf"))
	if err != nil {
		return nil
	}

	confs := map[string]string{}
	for _, confPath := range entries {
		data, err := os.ReadFile(confPath)
		if err != nil || !bytes.HasPrefix(data, wireguardHeader) {
			continue
		}

		confs[strings.TrimSuffix(filepath.Base(confPath), ".conf")] = string(data)
	}

	return confs
}

func sortedNames(confs map[string]string) []string {
	names := make([]string, 0, len(confs))
	for name := range confs {
		names = append(names, name)
	}

	sort.Strings(names)
	return names
}

func TearDownReplacedWireguard(previous map[string]string) error {
	var errs []error
	for _, name := range sortedNames(previous) {
		current, err := os.ReadFile(wireguardConfPath(name))
		if err == nil && string(current) == previous[name] {
			continue
		}

		removed := errors.Is(err, os.ErrNotExist)
		if err := tearDownWireguard(name, previous[name], removed); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

func tearDownWireguard(name, previous string, removed bool) error {
	if !wireguardLinkExists(name) {
		return nil
	}

	if err := os.MkdirAll(retiredWireguardDir, 0o700); err != nil {
		return err
	}

	confPath := filepath.Join(retiredWireguardDir, name+".conf")
	if err := os.WriteFile(confPath, []byte(previous), 0o600); err != nil {
		return err
	}

	defer func(path string) { _ = os.Remove(path) }(confPath)

	log.Info().Str("interface", name).Msg("wireguard down with the replaced config")
	downErr := runCmdOutput([]string{"wg-quick", "down", confPath}, 0)
	if downErr != nil {
		log.Warn().Err(downErr).Str("interface", name).Msg("wireguard down with the replaced config")
	}

	if !removed || !wireguardLinkExists(name) {
		return nil
	}

	if err := deleteWireguardLink(name); err != nil {
		return fmt.Errorf("delete wireguard %s: %w", name, errors.Join(downErr, err))
	}

	return nil
}

func pruneWireguardConf(name string) {
	confPath := wireguardConfPath(name)
	data, err := os.ReadFile(confPath)
	if err != nil || !bytes.HasPrefix(data, wireguardHeader) {
		return
	}

	if err := os.Remove(confPath); err != nil {
		log.Warn().Err(err).Str("interface", name).Msg("wireguard: remove stale conf")
		return
	}

	log.Info().Str("interface", name).Msg("wireguard: removed stale conf")
}
