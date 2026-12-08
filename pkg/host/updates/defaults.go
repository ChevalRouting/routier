package updates

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ChevalRouting/routier/pkg/config"
)

const repositoriesFile = "etc/apk/repositories"

func HostPackages(root string) *config.PackagesConfig {
	release, err := ReadRelease(filepath.Join(root, strings.TrimPrefix(AlpineReleasePath, "/")))
	if err != nil {
		return nil
	}

	data, err := os.ReadFile(filepath.Join(root, repositoriesFile))
	if err != nil {
		return nil
	}

	repos := PackagesFromRepositories(string(data), release)
	if repos == nil {
		return nil
	}

	return &config.PackagesConfig{Repositories: repos}
}

func PackagesFromRepositories(content string, release Release) *config.PackageRepositories {
	branch := release.Branch()
	lines := repositoryLines(content)
	repos := &config.PackageRepositories{Routier: &config.RoutierRepository{Channel: config.RoutierChannelNone}}
	mirror, routierFound := "", false
	for _, line := range lines {
		base, last, ok := strings.Cut(line, "/"+branch+"/")
		switch {
		case ok && (last == "main" || last == "community") && (mirror == "" || base == mirror) && !strings.Contains(base, " "):
			mirror = base
			repos.Alpine = append(repos.Alpine, last)
		case ok && slices.Contains(routierChannels, last) && !routierFound && !strings.Contains(base, " "):
			routierFound = true
			repos.Routier = &config.RoutierRepository{URL: base, Channel: last}
		case mirror != "" && line == "@testing "+mirror+"/edge/testing":
			repos.Testing = true
		default:
			repos.Extra = append(repos.Extra, line)
		}
	}

	if mirror == "" {
		return nil
	}

	repos.Mirror = mirror
	normalizeRepositories(repos)
	if !slices.Equal(repos.Lines(branch), lines) {
		return nil
	}

	return repos
}

func normalizeRepositories(repos *config.PackageRepositories) {
	if repos.Mirror == config.DefaultAlpineMirror {
		repos.Mirror = ""
	}

	if slices.Equal(repos.Alpine, []string{"main", "community"}) {
		repos.Alpine = nil
	}

	if repos.Routier.URL == config.DefaultRoutierRepo {
		repos.Routier.URL = ""
	}
}

func repositoryLines(content string) []string {
	var lines []string
	for _, line := range strings.Split(content, "\n") {
		line = strings.Join(strings.Fields(line), " ")
		if line != "" && !strings.HasPrefix(line, "#") {
			lines = append(lines, line)
		}
	}

	return lines
}
