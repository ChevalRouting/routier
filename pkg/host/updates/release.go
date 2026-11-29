package updates

import (
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
)

const AlpineReleasePath = "/etc/alpine-release"

var SupportedReleases = []string{"3.23", "3.24"}

var (
	releasePattern  = regexp.MustCompile(`^v?(\d+)\.(\d+)(\.\d+)?(_\w+)?$`)
	branchPattern   = regexp.MustCompile(`^v\d+\.\d+$`)
	routierChannels = []string{"nightly", "stable"}
)

type Release struct {
	Major int
	Minor int
}

type RepositoryChange struct {
	Old string
	New string
}

func ParseRelease(s string) (Release, error) {
	m := releasePattern.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return Release{}, fmt.Errorf("invalid Alpine release %q, expected X.Y", s)
	}

	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	return Release{Major: major, Minor: minor}, nil
}

func ReadRelease(path string) (Release, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Release{}, fmt.Errorf("read Alpine release: %w", err)
	}

	return ParseRelease(string(data))
}

func (r Release) String() string {
	return fmt.Sprintf("%d.%d", r.Major, r.Minor)
}

func (r Release) Branch() string {
	return "v" + r.String()
}

func (r Release) Next() Release {
	return Release{Major: r.Major, Minor: r.Minor + 1}
}

func (r Release) Less(o Release) bool {
	if r.Major != o.Major {
		return r.Major < o.Major
	}

	return r.Minor < o.Minor
}

func CheckReleaseJump(running, target Release, supported []string) error {
	if !running.Less(target) {
		return fmt.Errorf("target %s is not newer than the running Alpine %s: release downgrades are not supported, reinstall from an older ISO instead", target, running)
	}

	known := false
	for _, s := range supported {
		if s == target.String() {
			known = true
		}
	}

	if !known {
		return fmt.Errorf("this routier has no packages for Alpine %s (supported: %s)", target, strings.Join(supported, ", "))
	}

	if target != running.Next() {
		return fmt.Errorf("upgrade one Alpine release at a time: the next release after %s is %s", running, running.Next())
	}

	return nil
}

func RewriteRepositories(content string, from, to Release) (string, []RepositoryChange, error) {
	lines := strings.Split(content, "\n")
	var changes []RepositoryChange
	alpine := 0
	for i, line := range lines {
		rewritten, isAlpine, err := rewriteRepositoryLine(line, from, to)
		if err != nil {
			return "", nil, err
		}

		if isAlpine {
			alpine++
		}

		if rewritten != line {
			changes = append(changes, RepositoryChange{Old: strings.TrimSpace(line), New: strings.TrimSpace(rewritten)})
			lines[i] = rewritten
		}
	}

	if alpine == 0 {
		return "", nil, fmt.Errorf("no Alpine %s repository found in the repositories file", from.Branch())
	}

	return strings.Join(lines, "\n"), changes, nil
}

func PinRoutierRepositories(content string, release Release) string {
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		field, u, ok := repositoryURL(line)
		if !ok {
			continue
		}

		segments := strings.Split(strings.TrimRight(u.Path, "/"), "/")
		if !isRoutierRepository(segments) || isBranch(segments[len(segments)-2]) {
			continue
		}

		lines[i] = replaceURL(line, field, u, insertBranch(segments, release.Branch()))
	}

	return strings.Join(lines, "\n")
}

func rewriteRepositoryLine(line string, from, to Release) (string, bool, error) {
	field, u, ok := repositoryURL(line)
	if !ok {
		return line, false, nil
	}

	segments := strings.Split(strings.TrimRight(u.Path, "/"), "/")
	if isRoutierRepository(segments) {
		return rewriteRoutierLine(line, field, u, segments, from, to)
	}

	if !isAlpineRepository(u, segments) {
		return line, false, nil
	}

	for i, s := range segments {
		if s == "edge" {
			return "", false, fmt.Errorf("repository %s follows edge, not Alpine %s: fix /etc/apk/repositories first", field, from)
		}

		if !isBranch(s) {
			continue
		}

		if s == to.Branch() {
			return line, true, nil
		}

		if s != from.Branch() {
			return "", false, fmt.Errorf("repository %s is pinned to %s, expected %s: fix /etc/apk/repositories first", field, s, from.Branch())
		}

		segments[i] = to.Branch()
		return replaceURL(line, field, u, segments), true, nil
	}

	return line, false, nil
}

func rewriteRoutierLine(line, field string, u *url.URL, segments []string, from, to Release) (string, bool, error) {
	branch := segments[len(segments)-2]
	if !isBranch(branch) {
		return replaceURL(line, field, u, insertBranch(segments, to.Branch())), false, nil
	}

	if branch == to.Branch() {
		return line, false, nil
	}

	if branch != from.Branch() {
		return "", false, fmt.Errorf("routier repository %s is pinned to %s, expected %s: fix /etc/apk/repositories first", field, branch, from.Branch())
	}

	segments[len(segments)-2] = to.Branch()
	return replaceURL(line, field, u, segments), false, nil
}

func repositoryURL(line string) (string, *url.URL, bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return "", nil, false
	}

	for _, field := range strings.Fields(trimmed) {
		if !strings.Contains(field, "://") {
			continue
		}

		u, err := url.Parse(field)
		if err != nil || u.Host == "" {
			return "", nil, false
		}

		return field, u, true
	}

	return "", nil, false
}

func isAlpineRepository(u *url.URL, segments []string) bool {
	if strings.HasSuffix(u.Hostname(), "alpinelinux.org") {
		return true
	}

	for i := 0; i+1 < len(segments); i++ {
		if segments[i] == "alpine" && (isBranch(segments[i+1]) || segments[i+1] == "edge") {
			return true
		}
	}

	return false
}

func isRoutierRepository(segments []string) bool {
	if len(segments) < 2 {
		return false
	}

	last := segments[len(segments)-1]
	for _, c := range routierChannels {
		if last == c {
			return true
		}
	}

	return false
}

func isBranch(segment string) bool {
	return branchPattern.MatchString(segment)
}

func insertBranch(segments []string, branch string) []string {
	out := make([]string, 0, len(segments)+1)
	out = append(out, segments[:len(segments)-1]...)
	out = append(out, branch, segments[len(segments)-1])
	return out
}

func replaceURL(line, field string, u *url.URL, segments []string) string {
	next := *u
	next.Path = strings.Join(segments, "/")
	if strings.HasSuffix(u.Path, "/") {
		next.Path += "/"
	}

	return strings.Replace(line, field, next.String(), 1)
}
