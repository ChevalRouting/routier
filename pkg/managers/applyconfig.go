package managers

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/ChevalRouting/routier/pkg/apply"
	"github.com/ChevalRouting/routier/pkg/config"
	"github.com/ChevalRouting/routier/pkg/render"
	"github.com/ChevalRouting/routier/pkg/state/applylog"
	"github.com/ChevalRouting/routier/pkg/state/failures"
	"github.com/ChevalRouting/routier/pkg/svc"
	"github.com/ChevalRouting/routier/pkg/types"
	anyk "github.com/m-vinc/anyk"
	"github.com/rs/zerolog/log"
	"gopkg.in/yaml.v3"
)

var applyMu sync.Mutex

const LastAppliedPath = "/var/lib/routier/last-applied.yml"

func saveLastApplied(cfg *config.Config) bool {
	return writeLastApplied(LastAppliedPath, cfg)
}

func writeLastApplied(path string, cfg *config.Config) bool {
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return false
	}

	previous, _ := os.ReadFile(path)
	if err := os.WriteFile(path, data, 0600); err != nil {
		log.Warn().Err(err).Msg("save last-applied config")
	}

	return !bytes.Equal(previous, data)
}

func shouldArm(timeout int, snapID string, changed []string, configChanged bool) bool {
	return timeout > 0 && snapID != "" && (len(changed) > 0 || configChanged)
}

type ApplyOptions struct {
	DryRun        bool
	ReloadAll     bool
	Source        string
	ConfigPath    string
	PersistConfig []byte
}

func acquireApplyLock(ctx context.Context) (func(), error) {
	applyMu.Lock()

	dir := filepath.Dir(pendingFile)
	if err := os.MkdirAll(dir, 0700); err != nil {
		applyMu.Unlock()
		return nil, fmt.Errorf("create routier dir: %w", err)
	}

	f, err := os.OpenFile(filepath.Join(dir, "apply.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		applyMu.Unlock()
		return nil, fmt.Errorf("open apply lock: %w", err)
	}

	for {
		if ferr := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); ferr == nil {
			break
		} else if ferr != syscall.EWOULDBLOCK {
			_ = f.Close()
			applyMu.Unlock()
			return nil, fmt.Errorf("acquire apply lock: %w", ferr)
		}

		select {
		case <-ctx.Done():
			_ = f.Close()
			applyMu.Unlock()
			return nil, fmt.Errorf("waiting for apply lock: %w", ctx.Err())
		case <-time.After(250 * time.Millisecond):
		}
	}

	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
		applyMu.Unlock()
	}, nil
}

func rawArtifactErrors(err error) []types.ArtifactError {
	var ve *failures.ValidationError
	if errors.As(err, &ve) {
		return ve.Errors
	}

	return []types.ArtifactError{{Message: err.Error()}}
}

type armRequest struct {
	exclusive bool
	timeout   int
	persist   []byte
}

func ApplyConfig(ctx context.Context, cfg *config.Config, outputs []render.Output, opts ApplyOptions, warn ...*[]string) (snapID string, changed []string, err error) {
	var warnings *[]string
	if len(warn) > 0 {
		warnings = warn[0]
	}

	snapID, changed, _, err = applyConfig(ctx, cfg, outputs, opts, armRequest{}, warnings)

	return snapID, changed, err
}

func applyConfig(ctx context.Context, cfg *config.Config, outputs []render.Output, opts ApplyOptions, arm armRequest, warnings *[]string) (snapID string, changed []string, armed bool, err error) {
	source := opts.Source
	if source == "" {
		source = "cli"
	}

	var rec *applylog.Recorder
	if !opts.DryRun {
		release, lerr := acquireApplyLock(ctx)
		if lerr != nil {
			return "", nil, false, lerr
		}

		defer release()

		if arm.exclusive {
			if perr := RequireNoPending(); perr != nil {
				return "", nil, false, perr
			}
		}

		rec = applylog.Start(source, opts.ConfigPath)
		defer func() { finishApply(cfg, outputs, snapID, &err, source, rec) }()
	}

	if err := apply.PrepareDNSZoneSerials(cfg, outputs); err != nil {
		return "", nil, false, err
	}

	if !opts.DryRun {
		if verrs := svc.ValidateArtifactsBeforeApply(outputs); len(verrs) > 0 {
			ve := failures.NewValidationError(verrs)
			return "", nil, false, ve
		}
	}

	if err := apply.Hostname(cfg.Hostname, opts.DryRun); err != nil {
		return "", nil, false, err
	}

	if len(cfg.Users) > 0 {
		if err := apply.Users(cfg.Users, opts.DryRun); err != nil {
			return "", nil, false, err
		}
	}

	if err := apply.DNS(cfg.DNS, cfg.Hostname, opts.DryRun); err != nil {
		return "", nil, false, err
	}

	previousSwitches := render.ReadSwitchArtifacts()
	if len(outputs) > 0 {
		snapshotAlso := []string{LastAppliedPath}
		previous := map[string]string{}
		configPath := opts.configPath()
		if info, serr := os.Stat(configPath); serr == nil && info.Mode().IsRegular() {
			snapshotAlso = append(snapshotAlso, configPath)
			if content, ok := confirmedContent(configPath); ok && arm.persist == nil {
				previous[configPath] = content
			}
		}

		snapID, changed, err = apply.Write(outputs, opts.DryRun, previous, snapshotAlso...)
		if err != nil {
			return "", nil, false, err
		}
	}

	reloadNames := changed
	if opts.ReloadAll {
		reloadNames = make([]string, 0, len(outputs))
		for _, o := range outputs {
			reloadNames = append(reloadNames, o.Name)
		}
	}

	if err := svc.ReloadFromOutputs(reloadNames, cfg, opts.DryRun, warnings); err != nil {
		return snapID, changed, false, err
	}

	if err := reconcileSwitches(ctx, reloadNames, cfg, previousSwitches, snapID, opts.DryRun, source == "boot", warnings); err != nil {
		return snapID, changed, false, err
	}

	if err := svc.ReconcileServices(cfg, opts.DryRun); err != nil {
		return snapID, changed, false, err
	}

	if len(cfg.Services) > 0 {
		if err := svc.EnableServices(cfg.Services, opts.DryRun); err != nil {
			return snapID, changed, false, err
		}

		if err := svc.ReloadServices(cfg.Services, reloadNames, opts.DryRun); err != nil {
			return snapID, changed, false, err
		}
	}

	configChanged := false
	if !opts.DryRun {
		configChanged = saveLastApplied(cfg)
		pruneSwitchImages()
	}

	if shouldArm(arm.timeout, snapID, changed, configChanged) {
		if perr := setPending(snapID, arm.timeout, opts.Source, opts.configPath(), arm.persist); perr != nil {
			if warnings != nil {
				*warnings = append(*warnings, fmt.Sprintf("failed to set pending: %v", perr))
			}
		} else {
			armed = true
		}
	}

	return snapID, changed, armed, nil
}

func toAnykServices(services []config.AnycastService) []anyk.AnykService {
	out := make([]anyk.AnykService, len(services))
	for i, svc := range services {
		eps := make([]anyk.AnykEndpoint, len(svc.Endpoints))
		for j, ep := range svc.Endpoints {
			ae := anyk.AnykEndpoint{IP: ep.IP, Distance: ep.Distance}
			if ep.HTTPCheck != nil {
				ae.HTTPCheck = &anyk.AnykHTTPCheck{
					Verb:         ep.HTTPCheck.Verb,
					URL:          ep.HTTPCheck.URL,
					ExpectedCode: ep.HTTPCheck.ExpectedCode,
					Headers:      ep.HTTPCheck.Headers,
					Body:         ep.HTTPCheck.Body,
					Timeout:      ep.HTTPCheck.Timeout,
				}
			}

			if ep.DNSCheck != nil {
				ae.DNSCheck = &anyk.AnykDNSCheck{
					Resolver: ep.DNSCheck.Resolver,
					Type:     ep.DNSCheck.Type,
					Query:    ep.DNSCheck.Query,
					Expected: ep.DNSCheck.Expected,
					Timeout:  ep.DNSCheck.Timeout,
				}
			}

			eps[j] = ae
		}

		out[i] = anyk.AnykService{
			Name:       svc.Name,
			Active:     svc.Active,
			AnycastIPs: svc.AnycastIPs,
			Endpoints:  eps,
		}
	}

	return out
}

func preserveApplyFailure(rec *applylog.Recorder, source, snapID string, cfg *config.Config, outputs []render.Output, cause error) error {
	diagnostic := &failures.ApplyError{Cause: cause, LogID: rec.ID()}
	log.Error().Err(cause).Msg("configuration apply failed")
	if saveErr := failures.Save(rec.ID(), source, snapID, cfg, outputs, rawArtifactErrors(cause)); saveErr != nil {
		log.Warn().Err(saveErr).Msg("failed to preserve rendered artifacts")
	} else {
		diagnostic.BundleID = rec.ID()
		rec.MarkBundle()
		var ve *failures.ValidationError
		if errors.As(cause, &ve) {
			ve.BundleID = rec.ID()
		}
	}

	return diagnostic
}

func finishApply(cfg *config.Config, outputs []render.Output, snapID string, err *error, source string, rec *applylog.Recorder) {
	result := "applied"
	if *err != nil {
		result = "failed"
		*err = preserveApplyFailure(rec, source, snapID, cfg, outputs, *err)
	}

	rec.Finish(snapID, result)
}
