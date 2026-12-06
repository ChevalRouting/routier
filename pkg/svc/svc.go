package svc

import (
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ChevalRouting/routier/pkg/config"
	"github.com/ChevalRouting/routier/pkg/daemon/bind"
	"github.com/ChevalRouting/routier/pkg/daemon/kea"
	"github.com/ChevalRouting/routier/pkg/daemon/vtysh"
	"github.com/ChevalRouting/routier/pkg/net/netlink"
	"github.com/ChevalRouting/routier/pkg/render"
	"github.com/rs/zerolog/log"
)

type Action struct {
	Desc       string
	Args       []string
	Fallback   []string
	Timeout    time.Duration
	BestEffort bool
}

func runCmd(args []string, timeout time.Duration) error {
	out, err := runCombined(args, timeout)
	if len(out) > 0 {
		_, _ = os.Stdout.Write(out)
	}

	return err
}

func runCmdOutput(args []string, timeout time.Duration) error {
	out, err := runCombined(args, timeout)
	if err != nil && len(out) > 0 {
		return fmt.Errorf("%w\n%s", err, strings.TrimSpace(string(out)))
	}

	return err
}

func Reload(actions []Action, dryRun bool, warnings *[]string) error {
	for _, a := range actions {
		if dryRun {
			log.Info().Strs("cmd", a.Args).Msgf("would: %s", a.Desc)
			continue
		}

		log.Info().Msg(a.Desc)
		if err := runCmdOutput(a.Args, a.Timeout); err != nil {
			if a.BestEffort {
				log.Warn().Err(err).Msgf("%s failed (best-effort, continuing)", a.Desc)
				if warnings != nil {
					*warnings = append(*warnings, fmt.Sprintf("%s failed: %v", a.Desc, err))
				}

				continue
			}

			if len(a.Fallback) == 0 {
				return fmt.Errorf("%s: %w", a.Desc, err)
			}

			log.Warn().Err(err).Msgf("%s failed, falling back to: %s", a.Desc, strings.Join(a.Fallback, " "))
			if err2 := runCmdOutput(a.Fallback, 0); err2 != nil {
				return fmt.Errorf("%s (fallback): %w", a.Desc, err2)
			}
		}
	}

	return nil
}

type namedZone struct {
	name string
}

type reloadConfig struct {
	Sysctl      bool
	Nftables    bool
	FRRConf     bool
	FRRDaemons  bool
	Keepalived  bool
	RADVD       bool
	LLDP        bool
	Conntrackd  bool
	SSH         bool
	ModulesLoad bool
	GAI         bool
	KeaDHCP4    bool
	KeaDHCP6    bool
	KeaDDNS     bool
	Named       bool

	NamedZones []namedZone
}

var reconcileNetworkLinks = netlink.ReconcileLinksWithVPN

var reconcileNetworkState = netlink.ReconcileAddressesAndRoutes

func ReloadFromOutputs(names []string, cfg *config.Config, dryRun bool, warn ...*[]string) error {
	r := &reload{rc: parseReloadConfig(names), cfg: cfg, dryRun: dryRun, vpn: planVPN(names, cfg)}
	if len(warn) > 0 {
		r.warnings = warn[0]
	}

	if err := Reload(r.moduleActions(), dryRun, r.warnings); err != nil {
		return err
	}

	if err := r.reconcileNetwork(); err != nil {
		return err
	}

	nat64, err := prepareNAT64(cfg, dryRun)
	if err != nil {
		return err
	}

	completed := false
	defer nat64.rollbackUnlessCompleted(&completed)

	if err := Reload(r.firewallActions(), dryRun, r.warnings); err != nil {
		return err
	}

	if r.rc.Nftables && !dryRun {
		if err := clearBootFirewall(); err != nil {
			return err
		}
	}

	actions, err := r.reloadFRR()
	if err != nil {
		return err
	}

	if err := Reload(append(actions, r.serviceActions()...), dryRun, r.warnings); err != nil {
		return err
	}

	if dryRun {
		return nil
	}

	if err := r.applyRuntime(); err != nil {
		return err
	}

	if err := applySSHVRFs(cfg); err != nil {
		return err
	}

	if err := applyDNSVRFs(cfg); err != nil {
		return err
	}

	if err := nat64.finish(); err != nil {
		return err
	}

	completed = true
	return nil
}

type reload struct {
	rc       reloadConfig
	cfg      *config.Config
	dryRun   bool
	warnings *[]string
	vpn      vpnPlan
}

func parseReloadConfig(names []string) reloadConfig {
	rc := reloadConfig{}
	for _, n := range names {
		switch n {
		case "sysctl/routier.conf":
			rc.Sysctl = true
		case "nftables/routier.nft":
			rc.Nftables = true
		case "frr/frr.conf":
			rc.FRRConf = true
		case "frr/daemons":
			rc.FRRDaemons = true
		case "keepalived/keepalived.conf":
			rc.Keepalived = true
		case "radvd/radvd.conf":
			rc.RADVD = true
		case "lldp/lldpd.conf", "lldp/conf.d":
			rc.LLDP = true
		case "conntrackd/conntrackd.conf":
			rc.Conntrackd = true
		case "ssh/sshd_config":
			rc.SSH = true
		case "modules-load.d/routier.conf":
			rc.ModulesLoad = true
		case "gai/gai.conf":
			rc.GAI = true
		case "kea/kea-dhcp4.conf":
			rc.KeaDHCP4 = true
		case "kea/kea-dhcp6.conf":
			rc.KeaDHCP6 = true
		case "kea/kea-dhcp-ddns.conf":
			rc.KeaDDNS = true
		case render.NamedConfName:
			rc.Named = true
		}

		if strings.HasPrefix(n, render.NamedZoneName) {
			rc.NamedZones = append(rc.NamedZones, namedZone{name: n})
		}
	}

	return rc
}

func (r *reload) moduleActions() []Action {
	if !r.rc.ModulesLoad || r.cfg == nil {
		return nil
	}

	modules := r.cfg.KernelModules()
	actions := make([]Action, 0, len(modules))
	for _, mod := range modules {
		actions = append(actions, Action{Desc: "load kernel module " + mod, Args: []string{"modprobe", mod}, BestEffort: true})
	}

	return actions
}

func (r *reload) applyVPN() error {
	return applyVPN(r.cfg, r.vpn, r.dryRun, r.warnings)
}

func (r *reload) reconcileNetwork() error {
	switch {
	case r.cfg == nil:
		if err := r.applyVPN(); err != nil {
			return err
		}
	case r.dryRun:
		log.Info().Msg("would: reconcile network")
		if err := r.applyVPN(); err != nil {
			return err
		}
	default:
		if len(r.cfg.VRFs) > 0 {
			if err := ensureModule("vrf"); err != nil {
				return err
			}
		}

		if err := reconcileNetworkLinks(r.cfg, r.dryRun, r.applyVPN); err != nil {
			return err
		}
	}

	var sysctl []Action
	if r.rc.Sysctl {
		sysctl = append(sysctl, Action{Desc: "apply sysctl", Args: []string{"sysctl", "-p", "/etc/sysctl.d/99-routier.conf"}})
	}

	if err := Reload(sysctl, r.dryRun, r.warnings); err != nil {
		return err
	}

	if r.cfg == nil || r.dryRun {
		return nil
	}

	return reconcileNetworkState(r.cfg, r.dryRun)
}

var firewallRuleset = "/etc/nftables.d/routier.nft"

const firewallOutputName = "nftables/routier.nft"

func firewallActions() []Action {
	return []Action{
		{Desc: "validate nftables", Args: []string{"nft", "-c", "-f", firewallRuleset}},
		{Desc: "load nftables", Args: []string{"nft", "-f", firewallRuleset}},
	}
}

func (r *reload) firewallActions() []Action {
	if !r.rc.Nftables {
		return nil
	}

	return firewallActions()
}

func WithFirewall(names []string) []string {
	if _, err := os.Stat(firewallRuleset); err != nil {
		return names
	}

	for _, name := range names {
		if name == firewallOutputName {
			return names
		}
	}

	return append(append([]string{}, names...), firewallOutputName)
}

func RestoreFirewall() error {
	if _, err := os.Stat(firewallRuleset); err != nil {
		return nil
	}

	if err := Reload(firewallActions(), false, nil); err != nil {
		return err
	}

	return clearBootFirewall()
}

func (r *reload) validateAndRestartFRR(reason string) error {
	if r.dryRun {
		log.Info().Msg("would: validate frr config")
		log.Info().Msgf("would: restart frr (%s)", reason)
		return nil
	}

	if err := runCmdOutput([]string{"vtysh", "-C", "-f", "/etc/frr/frr.conf"}, 0); err != nil {
		return err
	}

	return frrRestart()
}

func (r *reload) startFRR(dryRunMsg string, restartCrashed bool) error {
	if r.dryRun {
		log.Info().Msg(dryRunMsg)
		return nil
	}

	if restartCrashed && frrStatus() == svcCrashed {
		return frrRestart()
	}

	return frrStart()
}

func (r *reload) reloadFRR() ([]Action, error) {
	if !r.rc.FRRConf && !r.rc.FRRDaemons {
		return nil, nil
	}

	running := frrStatus() == svcStarted
	switch {
	case r.rc.FRRDaemons && running:
		return nil, r.validateAndRestartFRR("daemons changed")
	case r.rc.FRRDaemons:
		return nil, r.startFRR("would: start frr (daemons changed)", false)
	case !running:
		return nil, r.startFRR("would: start frr", true)
	case bgpASNChanged():
		return nil, r.validateAndRestartFRR("bgp asn changed")
	}

	script := frrReloadScript()
	if script == "" {
		return nil, r.validateAndRestartFRR("no reload script")
	}

	return []Action{
		{Desc: "validate frr config", Args: []string{"vtysh", "-C", "-f", "/etc/frr/frr.conf"}},
		{Desc: "reload frr config", Args: []string{script, "--reload", "/etc/frr/frr.conf"}, Timeout: 60 * time.Second},
	}, nil
}

func reloadOrStart(service string, validate *Action) []Action {
	var actions []Action
	if validate != nil {
		actions = append(actions, *validate)
	}

	if ServiceRunning(service) {
		return append(actions, Action{Desc: "reload " + service, Args: []string{"rc-service", service, "reload"}})
	}

	return append(actions, startAction(service))
}

func namedSetupActions() []Action {
	return []Action{
		{Desc: "ensure named log dir", Args: []string{"install", "-d", "-m", "0750", "-o", "named", "-g", "named", filepath.Dir(render.NamedLog)}, BestEffort: true},
		{Desc: "ensure named run dir", Args: []string{"install", "-d", "-m", "0755", "-o", "named", "-g", "named", render.NamedRunDir}, BestEffort: true},
		{Desc: "ensure named work dir", Args: []string{"install", "-d", "-m", "0755", "-o", "named", "-g", "named", filepath.Dir(render.NamedStats)}, BestEffort: true},
		{Desc: "ensure named zone dir", Args: []string{"install", "-d", "-m", "0755", "-o", "named", "-g", "named", render.NamedZoneDir}},
		{Desc: "ensure rndc key", Args: []string{"sh", "-c", "test -s " + bind.RndcKey + " || rndc-confgen -a -c " + bind.RndcKey}, BestEffort: true},
		{Desc: "own named config", Args: []string{"chown", "root:named", render.NamedConfDest}},
		{Desc: "protect named config", Args: []string{"chmod", "0640", render.NamedConfDest}},
		{Desc: "own rndc key", Args: []string{"chown", "named:named", bind.RndcKey}, BestEffort: true},
		{Desc: "protect rndc key", Args: []string{"chmod", "0640", bind.RndcKey}, BestEffort: true},
	}
}

func (r *reload) serviceActions() []Action {
	rc := r.rc
	var actions []Action
	if rc.Keepalived {
		actions = append(actions, Action{Desc: "ensure keepalived run dir", Args: []string{"install", "-d", "-m", "0755", "/run/keepalived"}, BestEffort: true})
		actions = append(actions, reloadOrStart("keepalived", nil)...)
	}

	if rc.RADVD {
		actions = append(actions, reloadOrStart("radvd", &Action{Desc: "validate radvd config", Args: []string{"radvd", "-C", "/etc/radvd.conf", "-c"}})...)
	}

	if rc.LLDP && ServiceRunning("lldpd") {
		actions = append(actions, Action{Desc: "restart lldpd", Args: []string{"rc-service", "lldpd", "restart"}, BestEffort: true})
	}

	if rc.Conntrackd {
		restart := startAction("conntrackd")
		if ServiceRunning("conntrackd") {
			restart = Action{Desc: "restart conntrackd", Args: []string{"rc-service", "conntrackd", "restart"}}
		}

		restart.BestEffort = true
		actions = append(actions, restart)
	}

	if rc.SSH {
		actions = append(actions, reloadOrStart("sshd", &Action{Desc: "validate sshd config", Args: []string{"sshd", "-t"}})...)
	}

	if rc.KeaDHCP4 || rc.KeaDHCP6 || rc.KeaDDNS {
		actions = append(actions,
			Action{Desc: "ensure kea log dir", Args: []string{"install", "-d", "-m", "0750", "-o", "kea", "-g", "kea", "/var/log/kea"}, BestEffort: true},
			Action{Desc: "ensure kea run dir", Args: []string{"install", "-d", "-m", "0750", "-o", "kea", "-g", "kea", "/run/kea"}, BestEffort: true},
		)
	}

	if rc.Named || len(rc.NamedZones) > 0 {
		actions = append(actions, namedSetupActions()...)
	}

	return actions
}

func (r *reload) applyRuntime() error {
	rc := r.rc
	if rc.Named || len(rc.NamedZones) > 0 {
		if err := applyNamed(rc, r.cfg); err != nil {
			return err
		}
	}

	if rc.KeaDDNS {
		if err := applyKeaDDNS(); err != nil {
			return err
		}
	}

	if rc.KeaDHCP4 {
		if err := applyKeaServer("kea-dhcp4", "dhcp4"); err != nil {
			return err
		}
	}

	if rc.KeaDHCP6 {
		if err := applyKeaServer("kea-dhcp6", "dhcp6"); err != nil {
			return err
		}
	}

	if rc.FRRConf || rc.FRRDaemons || rc.Keepalived {
		syncVRRPHooks(r.cfg)
	}

	return nil
}

func pruneNamedZones(cfg *config.Config) {
	entries, err := os.ReadDir(render.NamedZoneDir)
	if err != nil {
		return
	}

	keep := map[string]bool{}
	if cfg != nil && cfg.DNS != nil && cfg.DNS.Server != nil {
		for _, z := range cfg.DNS.Server.Zones {
			keep[render.ZoneFileName(z.Name)] = true
		}

		for _, v := range cfg.DNS.Server.Views {
			for _, z := range v.Zones {
				keep[render.ZoneFileName(z.Name)] = true
			}
		}
	}

	for _, name := range render.DDNSZoneNames(cfg) {
		keep[render.ZoneFileName(name)] = true
	}

	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".zone") || keep[e.Name()] {
			continue
		}

		removeStaleZone(filepath.Join(render.NamedZoneDir, e.Name()))
	}

	pruneNamedViewZones(cfg)
}

func pruneNamedViewZones(cfg *config.Config) {
	root := filepath.Join(render.NamedZoneDir, "views")
	views, err := os.ReadDir(root)
	if err != nil {
		return
	}

	keep := render.DNSViewZoneFiles(cfg)
	for _, view := range views {
		if !view.IsDir() {
			continue
		}

		dir := filepath.Join(root, view.Name())
		files, err := os.ReadDir(dir)
		if err != nil {
			continue
		}

		for _, file := range files {
			if !file.IsDir() && strings.HasSuffix(file.Name(), ".zone") && !keep["views/"+view.Name()+"/"+file.Name()] {
				removeStaleZone(filepath.Join(dir, file.Name()))
			}
		}

		_ = os.Remove(dir)
	}
}

func removeStaleZone(path string) {
	if err := os.Remove(path); err != nil {
		log.Warn().Err(err).Str("file", path).Msg("named: remove stale zone file")
		return
	}

	log.Info().Str("file", path).Msg("named: removed stale zone file")
}

func applyNamed(rc reloadConfig, cfg *config.Config) error {
	ensureDynamicZones(cfg)

	if err := runCmdOutput([]string{"named-checkconf", render.NamedConfDest}, 0); err != nil {
		return fmt.Errorf("named: config invalid: %w", err)
	}

	pruneNamedZones(cfg)

	if !ServiceRunning("named") {
		if err := runCmd([]string{"rc-service", "named", "start"}, 0); err != nil {
			return fmt.Errorf("named: start failed: %w", err)
		}

		return nil
	}

	client, cerr := bind.LoadLocal()

	var plainZones []namedZone
	for _, output := range rc.NamedZones {
		zone := render.ZoneOriginFromName(output.name)
		if render.DDNSManagedZone(cfg, zone) {
			if cerr == nil {
				if err := syncDDNSZone(client, cfg, zone); err != nil {
					log.Warn().Err(err).Str("zone", zone).Msg("named: ddns zone sync failed")
				}
			}

			continue
		}

		plainZones = append(plainZones, output)
	}

	if !rc.Named && len(plainZones) > 0 && cerr == nil {
		reloaded := true
		for _, output := range plainZones {
			zone, view := render.ZoneOriginFromName(output.name), render.NamedZoneView(cfg, output.name)
			if err := client.ReloadZone(zone, view); err != nil {
				log.Warn().Err(err).Str("zone", zone).Str("view", view).Msg("named: zone reload failed")
				reloaded = false

				break
			}

			log.Info().Str("zone", zone).Str("view", view).Msg("named: zone reloaded")
		}

		if reloaded {
			return nil
		}
	}

	if cerr == nil && !rc.Named && len(plainZones) == 0 {
		return nil
	}

	if cerr == nil {
		if err := client.Reconfig(); err == nil {
			log.Info().Msg("named: reconfigured")
			syncNamedQueryLog(client, cfg)
			return nil
		} else {
			log.Warn().Err(err).Msg("named: rndc reconfig failed, falling back")
		}
	}

	if err := runCmd([]string{"rc-service", "named", "reload"}, 0); err == nil {
		return nil
	}

	if err := runCmd([]string{"rc-service", "named", "restart"}, 0); err != nil {
		return fmt.Errorf("named: restart failed: %w", err)
	}

	return nil
}

func syncNamedQueryLog(client *bind.Client, cfg *config.Config) {
	on := cfg.DNS != nil && cfg.DNS.Server != nil && cfg.DNS.Server.LogQueries
	if err := client.QueryLog(on); err != nil {
		log.Warn().Err(err).Bool("on", on).Msg("named: could not switch query logging")
	}
}

func syncDDNSZone(client *bind.Client, cfg *config.Config, zone string) error {
	path := filepath.Join(render.NamedZoneDir, render.ZoneFileName(zone))

	view := render.DNSZoneView(cfg)
	if err := client.Freeze(zone, view); err != nil {
		return fmt.Errorf("freeze %s: %w", zone, err)
	}

	thawed := false
	thaw := func() { thawZoneOnce(client, zone, view, &thawed) }
	defer thaw()

	frozen, err := readNoFollow(path)
	if err != nil {
		return fmt.Errorf("read frozen zone %s: %w", zone, err)
	}

	merged := render.MergeDDNSZone(cfg, zone, string(frozen))
	if merged == string(frozen) {
		return nil
	}

	if err := replaceFile(path, []byte(merged), 0644); err != nil {
		return fmt.Errorf("write merged zone %s: %w", zone, err)
	}

	if err := chownNamed(path); err != nil {
		log.Warn().Err(err).Str("file", path).Msg("ddns: own merged zone file")
	}

	thaw()
	log.Info().Str("zone", zone).Msg("named: ddns zone merged")

	return nil
}

func chownNamed(path string) error {
	named, err := user.Lookup("named")
	if err != nil {
		return err
	}

	uid, err := strconv.Atoi(named.Uid)
	if err != nil {
		return err
	}

	gid, err := strconv.Atoi(named.Gid)
	if err != nil {
		return err
	}

	return os.Lchown(path, uid, gid)
}

func readNoFollow(path string) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}

	defer func() { _ = f.Close() }()

	return io.ReadAll(f)
}

func replaceFile(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}

	defer func() { _ = os.Remove(tmp.Name()) }()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}

	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return err
	}

	if err := tmp.Close(); err != nil {
		return err
	}

	return os.Rename(tmp.Name(), path)
}

func applyKeaDDNS() error {
	file := "/etc/kea/kea-dhcp-ddns.conf"
	if err := runCmdOutput([]string{"kea-dhcp-ddns", "-t", file}, 0); err != nil {
		return fmt.Errorf("kea-dhcp-ddns: config invalid: %w", err)
	}

	if !ServiceRunning("kea-dhcp-ddns") {
		if err := runCmd([]string{"rc-service", "kea-dhcp-ddns", "start"}, 0); err != nil {
			return fmt.Errorf("kea-dhcp-ddns: start failed: %w", err)
		}

		return nil
	}

	if err := runCmd([]string{"rc-service", "kea-dhcp-ddns", "restart"}, 0); err != nil {
		return fmt.Errorf("kea-dhcp-ddns: restart failed: %w", err)
	}

	return nil
}

func ensureDynamicZones(cfg *config.Config) {
	if !render.DDNSActive(cfg) {
		return
	}

	for _, name := range render.DDNSZoneNames(cfg) {
		path := filepath.Join(render.NamedZoneDir, render.ZoneFileName(name))
		if info, err := os.Lstat(path); err == nil {
			if !info.Mode().IsRegular() {
				log.Warn().Str("file", path).Msg("ddns: zone file is not a regular file, leaving it alone")
				continue
			}

			if err := chownNamed(path); err != nil {
				log.Warn().Err(err).Str("file", path).Msg("ddns: own existing zone file")
			}

			continue
		}

		content := render.DDNSBootstrapZoneFile(cfg, name)
		if err := replaceFile(path, []byte(content), 0644); err != nil {
			log.Warn().Err(err).Str("file", path).Msg("ddns: write bootstrap zone file")
			continue
		}

		if err := chownNamed(path); err != nil {
			log.Warn().Err(err).Str("file", path).Msg("ddns: own bootstrap zone file")
		}

		log.Info().Str("zone", name).Str("file", path).Msg("ddns: created dynamic zone")
	}
}

func applyKeaServer(svcName, service string) error {
	file := "/etc/kea/" + svcName + ".conf"
	if err := runCmdOutput([]string{svcName, "-t", file}, 0); err != nil {
		return fmt.Errorf("kea %s: config invalid: %w", svcName, err)
	}

	ensureNetProvider()

	if !ServiceRunning(svcName) {
		if err := runCmd([]string{"rc-service", svcName, "start"}, 0); err != nil {
			return fmt.Errorf("kea %s: start failed: %w", svcName, err)
		}

		return nil
	}

	if client, err := kea.LoadLocal(); err == nil {
		if err := client.ConfigReload(service); err == nil {
			log.Info().Str("service", svcName).Msg("kea: config reloaded")
			return nil
		} else {
			log.Warn().Err(err).Str("service", svcName).Msg("kea: config-reload failed, restarting")
		}
	}

	if err := runCmd([]string{"rc-service", svcName, "restart"}, 0); err != nil {
		return fmt.Errorf("kea %s: restart failed: %w", svcName, err)
	}

	return nil
}

func ensureModule(name string) error {
	if _, err := os.Stat("/sys/module/" + strings.ReplaceAll(name, "-", "_")); err == nil {
		return nil
	}

	out, err := runCombined([]string{"modprobe", name}, 0)
	if err != nil {
		return fmt.Errorf("load kernel module %s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}

	return nil
}

func ensureNetProvider() {
	if ServiceRunning("routier-net") {
		return
	}

	if err := runCmd([]string{"rc-service", "routier-net", "start"}, 0); err != nil {
		log.Debug().Err(err).Msg("start routier-net net provider")
	}
}

type svcStatus int

const (
	svcStopped svcStatus = iota
	svcStarted
	svcCrashed
)

func getServiceStatus(name string) svcStatus {
	out, _ := runCombined([]string{"rc-service", "--nocolor", name, "status"}, 0)

	combined := strings.ToLower(string(out))
	if strings.Contains(combined, "status: started") || strings.Contains(combined, "status: starting") {
		return svcStarted
	}

	if strings.Contains(combined, "status: crashed") {
		return svcCrashed
	}

	return svcStopped
}

func ServiceRunning(name string) bool {
	return getServiceStatus(name) == svcStarted
}

func RestartService(name string) error {
	return runCmdOutput([]string{"rc-service", name, "restart"}, 90*time.Second)
}

func frrStatus() svcStatus {
	outb, _ := runCombined([]string{"rc-service", "--nocolor", "frr", "status"}, 0)

	output := string(outb)
	lower := strings.ToLower(output)

	if strings.Contains(lower, "status: starting") {
		return svcStarted
	}

	hasRunning := false
	hasFailed := false
	for line := range strings.SplitSeq(output, "\n") {
		lineLower := strings.ToLower(strings.TrimSpace(line))
		if !strings.HasPrefix(lineLower, "status of ") {
			continue
		}

		if strings.HasSuffix(lineLower, ": running") {
			hasRunning = true
		} else if strings.HasSuffix(lineLower, ": failed") {
			hasFailed = true
		}
	}

	if hasRunning {
		return svcStarted
	}

	if hasFailed {
		return svcCrashed
	}

	return svcStopped
}

func startAction(name string) Action {
	if getServiceStatus(name) == svcCrashed {
		return Action{Desc: "restart " + name + " (crashed)", Args: []string{"rc-service", name, "restart"}}
	}

	return Action{Desc: "start " + name, Args: []string{"rc-service", name, "start"}}
}

func frrWaitReady(timeout time.Duration) error {
	return vtysh.WaitReady(timeout)
}

func frrStart() error {
	log.Info().Msg("start frr")
	if err := runCmd([]string{"rc-service", "frr", "start"}, 90*time.Second); err == nil {
		return nil
	}

	log.Warn().Msg("frr start script did not complete cleanly, checking if daemons are up")
	return frrWaitReady(30 * time.Second)
}

func frrRestart() error {
	log.Info().Msg("restart frr")
	if err := runCmd([]string{"rc-service", "frr", "restart"}, 90*time.Second); err == nil {
		return nil
	}

	log.Warn().Msg("frr restart script did not complete cleanly, checking if daemons are up")
	return frrWaitReady(30 * time.Second)
}

func frrReloadScript() string {
	for _, candidate := range []string{"/usr/lib/frr/frr-reload.py", "/usr/lib/frr/frr-reload"} {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}

	return ""
}

type serviceEntry struct {
	name       string
	needed     bool
	bestEffort bool
	afterLinks bool
}

func ReconcileServices(cfg *config.Config, dryRun bool) error {
	needFRR := cfg.Routing != nil

	needKeepalived := cfg.HA != nil && len(cfg.HA.VRRP) > 0

	needRAVD := cfg.Routing != nil &&
		cfg.Routing.RADVD != nil &&
		len(cfg.Routing.RADVD.Interfaces) > 0

	needConntrackd := cfg.HA != nil && cfg.HA.Conntrackd != nil

	needLLDP := cfg.Monitoring != nil && cfg.Monitoring.LLDP != nil && cfg.Monitoring.LLDP.Enabled

	needKea := render.LocalKeaEnabled(cfg)
	needKeaV4 := needKea && len(cfg.DHCP.Subnets4) > 0
	needKeaV6 := needKea && len(cfg.DHCP.Subnets6) > 0
	needKeaDDNS := render.DDNSActive(cfg)

	frrSt := frrStatus()
	switch {
	case needFRR && frrSt != svcStarted:
		if dryRun {
			log.Info().Msgf("would: start frr (state: %v)", frrSt)
		} else {
			log.Info().Msgf("start frr (state: %v)", frrSt)
			if frrSt == svcCrashed {
				if err := frrRestart(); err != nil {
					return err
				}
			} else {
				if err := frrStart(); err != nil {
					return err
				}
			}
		}
	case !needFRR && frrSt == svcStarted:
		if dryRun {
			log.Info().Msg("would: stop frr (no longer needed)")
		} else {
			log.Info().Msg("stop frr (no longer needed)")
			if err := runCmd([]string{"rc-service", "frr", "stop"}, 0); err != nil {
				log.Warn().Err(err).Msg("stop frr failed")
			}
		}
	}

	if !dryRun && (needKeaV4 || needKeaV6) {
		ensureNetProvider()
	}

	services := []serviceEntry{
		{name: "routier-ui", needed: true},
		{name: "keepalived", needed: needKeepalived},
		{name: "radvd", needed: needRAVD},
		{name: "lldpd", needed: needLLDP, bestEffort: true},
		{name: "conntrackd", needed: needConntrackd, bestEffort: true},
		{name: "kea-dhcp4", needed: needKeaV4, bestEffort: true, afterLinks: true},
		{name: "kea-dhcp6", needed: needKeaV6, bestEffort: true, afterLinks: true},
		{name: "kea-dhcp-ddns", needed: needKeaDDNS, bestEffort: true, afterLinks: true},
		{name: "named", needed: render.LocalDNSServerEnabled(cfg), bestEffort: true},
	}

	for _, s := range services {
		status := getServiceStatus(s.name)
		switch {
		case s.needed && status != svcStarted:
			verb := "start"
			if status == svcCrashed {
				verb = "restart"
			}

			if dryRun {
				log.Info().Msgf("would: %s %s (needed, state: %s)", verb, s.name, map[svcStatus]string{svcStopped: "stopped", svcCrashed: "crashed"}[status])
				continue
			}

			log.Info().Msgf("%s %s (state: %s)", verb, s.name, map[svcStatus]string{svcStopped: "stopped", svcCrashed: "crashed"}[status])
			if err := runCmd([]string{"rc-service", s.name, verb}, 0); err != nil {
				if s.bestEffort {
					log.Warn().Err(err).Msgf("%s %s failed (best-effort, continuing)", verb, s.name)
					continue
				}

				return fmt.Errorf("%s %s: %w", verb, s.name, err)
			}
		case !s.needed && status == svcStarted:
			if dryRun {
				log.Info().Msgf("would: stop %s (no longer needed)", s.name)
				continue
			}

			log.Info().Msgf("stop %s (no longer needed)", s.name)
			if err := runCmd([]string{"rc-service", s.name, "stop"}, 0); err != nil {
				log.Warn().Err(err).Msgf("stop %s failed", s.name)
			}
		}

		setBootRunlevel(s.name, s.needed && !s.afterLinks, dryRun)
	}

	setBootRunlevel("frr", needFRR, dryRun)
	return nil
}

func setBootRunlevel(name string, enabled, dryRun bool) {
	if dryRun {
		return
	}

	if inDefaultRunlevel(name) == enabled {
		return
	}

	verb := "add"
	if !enabled {
		verb = "del"
	}

	if err := runCmd([]string{"rc-update", verb, name, "default"}, 0); err != nil {
		log.Warn().Err(err).Msgf("rc-update %s %s failed", verb, name)
	}
}

func inDefaultRunlevel(name string) bool {
	out, err := runCombined([]string{"rc-update", "show", "default"}, 0)
	if err != nil {
		return false
	}

	for _, line := range strings.Split(string(out), "\n") {
		if fields := strings.Fields(line); len(fields) > 0 && fields[0] == name {
			return true
		}
	}

	return false
}

func thawZoneOnce(client *bind.Client, zone, view string, thawed *bool) {
	if *thawed {
		return
	}

	*thawed = true
	if err := client.Thaw(zone, view); err != nil {
		log.Warn().Err(err).Str("zone", zone).Msg("named: thaw failed")
	}
}
