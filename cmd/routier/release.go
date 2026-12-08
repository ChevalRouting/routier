package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/ChevalRouting/routier/pkg/apply"
	"github.com/ChevalRouting/routier/pkg/config"
	"github.com/ChevalRouting/routier/pkg/host/boot"
	"github.com/ChevalRouting/routier/pkg/host/updates"
	"github.com/ChevalRouting/routier/pkg/managers"
	"github.com/ChevalRouting/routier/pkg/render"
	"github.com/ChevalRouting/routier/pkg/state/backup"
	"github.com/spf13/cobra"
)

const (
	repositoriesPath = "/etc/apk/repositories"
	releaseBackupDir = "/var/lib/routier/backups"
)

type releaseOptions struct {
	target    string
	packages  string
	backupDir string
	dryRun    bool
	yes       bool
	reboot    bool
}

type releaseUpgrade struct {
	opts        releaseOptions
	out         io.Writer
	running     updates.Release
	target      updates.Release
	packages    string
	original    []byte
	rewritten   string
	plan        updates.Plan
	backupPath  string
	savedRepos  string
	transaction bool
	apk         updates.APK
	managed     *config.PackageRepositories
}

func runReleaseUpgrade(cmd *cobra.Command, opts releaseOptions, logPath string) error {
	ctx := cmd.Context()
	out, closeLog := upgradeLog(cmd.OutOrStdout(), logPath)
	defer closeLog()

	u := &releaseUpgrade{opts: opts, out: out}
	if err := u.check(); err != nil {
		return err
	}

	if err := u.preflight(ctx); err != nil {
		return err
	}

	if opts.dryRun {
		u.say("\ndry run: nothing was changed.")
		return nil
	}

	if !opts.yes && !confirmRelease(cmd, u.target) {
		return nil
	}

	started := time.Now()
	_ = updates.WriteStatus(updates.JobStatus{State: updates.StateRunning, StartedAt: started, SelfUpdate: true})
	upErr := u.apply(ctx)
	status := updates.JobStatus{
		State:          updates.StateDone,
		StartedAt:      started,
		FinishedAt:     time.Now(),
		RebootRequired: u.transaction,
		SelfUpdate:     true,
	}
	if upErr != nil {
		status.State = updates.StateFailed
		status.Error = upErr.Error()
	}

	_ = updates.WriteStatus(status)
	if upErr != nil {
		return upErr
	}

	u.say("\nAlpine %s upgrade complete. A reboot is required: routier boot applies the configuration with the new packages.", u.target)
	if !opts.reboot {
		u.say("reboot when ready, then check BGP sessions, VRRP, VPNs and the web UI.")
		return nil
	}

	u.say("rebooting...")
	return exec.Command("reboot").Run()
}

func (u *releaseUpgrade) check() error {
	if boot.IsLive() {
		return fmt.Errorf("cannot upgrade the live image: changes do not persist. Install to disk with setup-routier or rebuild the ISO")
	}

	if err := managers.RequireNoPending(); err != nil {
		return err
	}

	if updates.ReadStatus().State == updates.StateRunning {
		return fmt.Errorf("an upgrade is already running (%s)", updates.StatusPath)
	}

	target, err := updates.ParseRelease(u.opts.target)
	if err != nil {
		return err
	}

	running, err := updates.ReadRelease(updates.AlpineReleasePath)
	if err != nil {
		return err
	}

	if err := updates.CheckReleaseJump(running, target, updates.SupportedReleases); err != nil {
		return err
	}

	u.running, u.target = running, target
	u.loadPackages()
	if u.opts.packages == "" {
		return nil
	}

	dir, err := filepath.Abs(u.opts.packages)
	if err != nil {
		return err
	}

	index := filepath.Join(dir, boot.HostArch(), "APKINDEX.tar.gz")
	if _, err := os.Stat(index); err != nil {
		return fmt.Errorf("--packages must be a signed apk repository with %s: %w", index, err)
	}

	u.packages = dir
	return nil
}

func (u *releaseUpgrade) loadPackages() {
	cfg, err := config.Load(defaultConfigPath)
	if err != nil || cfg.Packages == nil {
		return
	}

	u.apk = updates.APKFor(cfg.Packages)
	u.managed = cfg.Packages.Repositories
}

func (u *releaseUpgrade) preflight(ctx context.Context) error {
	original, err := os.ReadFile(repositoriesPath)
	if err != nil {
		return err
	}

	u.original = original
	u.say("Alpine %s -> %s", u.running, u.target)
	if err := u.rewriteRepositories(); err != nil {
		return err
	}

	if u.packages != "" {
		u.say("  local packages: %s", u.packages)
	}

	tmp, err := os.CreateTemp("", "routier-repositories-")
	if err != nil {
		return err
	}

	defer func(path string) { _ = os.Remove(path) }(tmp.Name())
	_, werr := tmp.WriteString(u.repositoriesWithPackages())
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		return err
	}

	u.say("\nchecking the Alpine %s repositories...", u.target)
	if err := u.apk.Run(ctx, u.out, "update", "--repositories-file", tmp.Name()); err != nil {
		return fmt.Errorf("the Alpine %s repositories are not reachable: %w", u.target, err)
	}

	u.say("simulating the upgrade...")
	var sim bytes.Buffer
	simErr := u.apk.Run(ctx, &sim, "upgrade", "--available", "--simulate", "--repositories-file", tmp.Name())
	if simErr != nil {
		_, _ = u.out.Write(sim.Bytes())
		return fmt.Errorf("the simulated upgrade failed, nothing was changed: %w", simErr)
	}

	u.plan = updates.ParsePlan(sim.String())
	if err := updates.CheckReleasePlan(u.plan, u.target, installedRoutierPackages()); err != nil {
		return err
	}

	u.printPlan()
	return nil
}

func (u *releaseUpgrade) rewriteRepositories() error {
	if u.managed != nil {
		u.rewritten = render.APKRepositories(u.managed, u.target)
		u.say("repositories: rendered from packages.repositories for %s", u.target.Branch())
		for _, line := range u.managed.Lines(u.target.Branch()) {
			u.say("  %s", line)
		}

		return nil
	}

	rewritten, changes, err := updates.RewriteRepositories(string(u.original), u.running, u.target)
	if err != nil {
		return err
	}

	u.rewritten = rewritten
	u.say("repositories:")
	if len(changes) == 0 {
		u.say("  already on %s", u.target.Branch())
	}

	for _, c := range changes {
		u.say("  %s\n    -> %s", c.Old, c.New)
	}

	return nil
}

func (u *releaseUpgrade) apply(ctx context.Context) error {
	if err := u.takeBackup(); err != nil {
		return fmt.Errorf("backup failed, nothing was changed: %w", err)
	}

	u.savedRepos = fmt.Sprintf("%s.%s", repositoriesPath, u.running.Branch())
	if err := saveOnce(u.savedRepos, u.original); err != nil {
		return fmt.Errorf("save %s: %w", repositoriesPath, err)
	}

	if err := os.WriteFile(repositoriesPath, []byte(u.rewritten), 0644); err != nil {
		return u.restoreRepositories(fmt.Errorf("write %s: %w", repositoriesPath, err))
	}

	u.say("%s now points at %s (previous file: %s)", repositoriesPath, u.target.Branch(), u.savedRepos)
	if err := u.apk.Run(ctx, u.out, "update"); err != nil {
		return u.restoreRepositories(fmt.Errorf("apk update: %w", err))
	}

	args := []string{"upgrade", "--available"}
	if u.packages != "" {
		args = append(args, "--repository", u.packages)
	}

	u.say("\nupgrading %d packages to Alpine %s...", len(u.plan.Steps), u.target)
	u.transaction = true
	if err := u.apk.Run(ctx, u.out, args...); err != nil {
		u.printRecovery(args)
		return fmt.Errorf("apk upgrade: %w", err)
	}

	if now, err := updates.ReadRelease(updates.AlpineReleasePath); err != nil || now != u.target {
		u.printRecovery(args)
		return fmt.Errorf("%s does not read %s after the upgrade", updates.AlpineReleasePath, u.target)
	}

	return u.syncBootloader()
}

func (u *releaseUpgrade) restoreRepositories(cause error) error {
	if err := os.WriteFile(repositoriesPath, u.original, 0644); err != nil {
		return fmt.Errorf("%w; restoring %s also failed: %v, copy %s back by hand", cause, repositoriesPath, err, u.savedRepos)
	}

	u.say("restored %s, nothing else was changed.", repositoriesPath)
	return cause
}

func (u *releaseUpgrade) takeBackup() error {
	cfg, err := config.Load(defaultConfigPath)
	if err != nil {
		return err
	}

	dir := u.opts.backupDir
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}

	name := fmt.Sprintf("routier-backup-before-alpine-%s-%s.tar.zst", u.target, time.Now().Format("20060102-150405"))
	u.backupPath = filepath.Join(dir, name)
	if err := backup.Create(u.backupPath, defaultConfigPath, cfg); err != nil {
		return err
	}

	u.say("backup: %s", u.backupPath)
	if infos, err := apply.ListSnapshotInfos(); err == nil && len(infos) > 0 {
		u.say("running config snapshot: %s (%s)", infos[0].ID, infos[0].Time.Format(time.RFC3339))
	}

	u.say("copy the backup off the router before rebooting.")
	return nil
}

func (u *releaseUpgrade) syncBootloader() error {
	if _, owned := boot.OwnedRootArgs("/"); !owned {
		u.say("bootloader: no routier-managed /boot/grub/grub.cfg, nothing to sync. Check /boot before rebooting.")
		return nil
	}

	chosen, written, note, err := boot.Reconcile("/", boot.HostArch())
	if err != nil {
		u.say("bootloader: %v. Check /boot/grub/grub.cfg before rebooting.", err)
		return nil
	}

	if note != "" {
		u.say("bootloader: %s", note)
	}

	if written {
		u.say("bootloader: boots linux-%s (%s)", chosen.Flavor, chosen.Version)
	}

	if err := boot.Settle(chosen.Flavor); err != nil {
		u.say("bootloader: %v. Do not reboot: run sync, check /boot with grub-fstest, and only reboot once it reads the kernel and initramfs.", err)
		return fmt.Errorf("bootloader check: %w", err)
	}

	u.say("bootloader: GRUB reads vmlinuz-%s and initramfs-%s as written", chosen.Flavor, chosen.Flavor)
	return nil
}

func (u *releaseUpgrade) printPlan() {
	p := u.plan
	u.say("\nplan: %d package changes (%d upgraded, %d downgraded, %d replaced, %d installed, %d removed)",
		len(p.Steps), p.Count(updates.ActionUpgrade), p.Count(updates.ActionDowngrade), p.Count(updates.ActionReplace),
		p.Count(updates.ActionInstall), p.Count(updates.ActionPurge))
	for _, name := range append([]string{"alpine-release", "frr"}, installedKernelNames()...) {
		if step, ok := p.Find(name); ok {
			u.say("  %s", step)
		}
	}

	for _, name := range installedRoutierPackages() {
		if step, ok := p.Find(name); ok {
			u.say("  %s", step)
		}
	}

	if names := p.Names(updates.ActionDowngrade); len(names) > 0 {
		u.say("  downgraded to the %s build: %s", u.target, strings.Join(names, ", "))
	}

	if names := p.Names(updates.ActionPurge); len(names) > 0 {
		u.say("  removed: %s", strings.Join(names, ", "))
	}
}

func (u *releaseUpgrade) printRecovery(args []string) {
	u.say(`
the Alpine %[1]s upgrade failed after the package transaction started.
the system may be partly upgraded: do not reboot before apk is consistent.
  repositories: %[2]s (previous file: %[3]s)
  retry:        %[8]s fix && %[8]s %[4]s
  inspect:      %[8]s %[4]s --simulate
  resume:       routier upgrade --release %[1]s, while %[7]s still reads %[5]s
if it cannot be repaired, roll back: reinstall Alpine %[5]s from the routier ISO, then
  routier restore %[6]s`,
		u.target, repositoriesPath, u.savedRepos, strings.Join(args, " "), u.running, u.backupPath, updates.AlpineReleasePath, u.apk.CommandLine())
}

func (u *releaseUpgrade) repositoriesWithPackages() string {
	content := strings.TrimRight(u.rewritten, "\n") + "\n"
	if u.packages != "" {
		content += u.packages + "\n"
	}

	return content
}

func (u *releaseUpgrade) say(format string, args ...any) {
	_, _ = fmt.Fprintf(u.out, format+"\n", args...)
}

func installedRoutierPackages() []string {
	names := []string{"routier", "routier-openrc"}
	matches, _ := filepath.Glob("/usr/share/routier/kernel-*")
	for _, m := range matches {
		names = append(names, "routier-kernel-"+strings.TrimPrefix(filepath.Base(m), "kernel-"))
	}

	return names
}

func installedKernelNames() []string {
	kernels, _ := boot.DetectKernels("/")
	seen := map[string]bool{}
	var names []string
	for _, k := range kernels {
		if !seen[k.Flavor] {
			seen[k.Flavor] = true
			names = append(names, "linux-"+k.Flavor)
		}
	}

	return names
}

func saveOnce(path string, data []byte) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	}

	return os.WriteFile(path, data, 0644)
}

func confirmRelease(cmd *cobra.Command, target updates.Release) bool {
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "\nUpgrade this router to Alpine %s now? [y/N] ", target)
	line, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
	line = strings.TrimSpace(strings.ToLower(line))
	return line == "y" || line == "yes"
}

func upgradeLog(out io.Writer, logPath string) (io.Writer, func()) {
	if logPath == "" {
		return out, func() {}
	}

	if err := os.MkdirAll(filepath.Dir(logPath), 0755); err != nil {
		return out, func() {}
	}

	f, err := os.Create(logPath)
	if err != nil {
		return out, func() {}
	}

	return io.MultiWriter(out, f), func() { _ = f.Close() }
}
