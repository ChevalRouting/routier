package updates

import (
	"context"
	"io"
	"os"
	"os/exec"

	"github.com/ChevalRouting/routier/pkg/config"
)

type APK struct {
	VRF   string
	Proxy string
}

func APKFor(p *config.PackagesConfig) APK {
	return APK{VRF: p.APKVRF(), Proxy: p.APKProxy()}
}

func LoadAPK(configPath string) APK {
	cfg, err := config.Load(configPath)
	if err != nil {
		return APK{}
	}

	return APKFor(cfg.Packages)
}

func (a APK) Command(ctx context.Context, args ...string) *exec.Cmd {
	name, argv := "apk", args
	if a.VRF != "" {
		name, argv = "ip", append([]string{"vrf", "exec", a.VRF, "apk"}, args...)
	}

	cmd := exec.CommandContext(ctx, name, argv...)
	if a.Proxy != "" {
		cmd.Env = append(os.Environ(), "http_proxy="+a.Proxy, "https_proxy="+a.Proxy, "HTTP_PROXY="+a.Proxy, "HTTPS_PROXY="+a.Proxy)
	}

	return cmd
}

func (a APK) CommandLine() string {
	if a.VRF == "" {
		return "apk"
	}

	return "ip vrf exec " + a.VRF + " apk"
}

func (a APK) Run(ctx context.Context, w io.Writer, args ...string) error {
	cmd := a.Command(ctx, args...)
	cmd.Stdout = w
	cmd.Stderr = w
	return cmd.Run()
}
