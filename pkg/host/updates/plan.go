package updates

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

const (
	ActionInstall   = "Installing"
	ActionUpgrade   = "Upgrading"
	ActionDowngrade = "Downgrading"
	ActionReplace   = "Replacing"
	ActionReinstall = "Reinstalling"
	ActionPurge     = "Purging"
)

var planLinePattern = regexp.MustCompile(`^\(\s*\d+/\d+\)\s+(\w+)\s+(\S+)\s+\((.*)\)\s*$`)

type PlanStep struct {
	Action string `json:"action"`
	Name   string `json:"name"`
	Old    string `json:"old,omitempty"`
	New    string `json:"new,omitempty"`
}

type Plan struct {
	Steps []PlanStep `json:"steps"`
}

func ParsePlan(out string) Plan {
	index := map[string]int{}
	var plan Plan
	for _, line := range strings.Split(out, "\n") {
		m := planLinePattern.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}

		step := PlanStep{Action: m[1], Name: m[2]}
		if old, next, ok := strings.Cut(m[3], " -> "); ok {
			step.Old, step.New = strings.TrimSpace(old), strings.TrimSpace(next)
		} else if step.Action == ActionPurge {
			step.Old = strings.TrimSpace(m[3])
		} else {
			step.New = strings.TrimSpace(m[3])
		}

		if i, seen := index[step.Name]; seen {
			plan.Steps[i] = step
			continue
		}

		index[step.Name] = len(plan.Steps)
		plan.Steps = append(plan.Steps, step)
	}

	return plan
}

func (p Plan) Find(name string) (PlanStep, bool) {
	for _, s := range p.Steps {
		if s.Name == name {
			return s, true
		}
	}

	return PlanStep{}, false
}

func (p Plan) Replaces(name string) bool {
	s, ok := p.Find(name)
	if !ok {
		return false
	}

	return s.Action == ActionUpgrade || s.Action == ActionDowngrade || s.Action == ActionReplace
}

func (p Plan) Count(action string) int {
	n := 0
	for _, s := range p.Steps {
		if s.Action == action {
			n++
		}
	}

	return n
}

func (p Plan) Names(action string) []string {
	var names []string
	for _, s := range p.Steps {
		if s.Action == action {
			names = append(names, s.Name)
		}
	}

	sort.Strings(names)
	return names
}

func (s PlanStep) String() string {
	switch {
	case s.Old != "" && s.New != "":
		return fmt.Sprintf("%s %s -> %s", s.Name, s.Old, s.New)
	case s.Old != "":
		return fmt.Sprintf("%s %s (removed)", s.Name, s.Old)
	default:
		return fmt.Sprintf("%s %s (new)", s.Name, s.New)
	}
}

func CheckReleasePlan(plan Plan, target Release, required []string) error {
	if len(plan.Steps) == 0 {
		return fmt.Errorf("the simulated upgrade changes nothing")
	}

	step, ok := plan.Find("alpine-release")
	if !ok || !strings.HasPrefix(step.New, target.String()+".") {
		return fmt.Errorf("the simulated upgrade does not move alpine-release to %s", target)
	}

	for _, name := range required {
		if !plan.Replaces(name) {
			return fmt.Errorf("the target repositories offer no %s build other than the installed one: pass --packages with the %s packages built for Alpine %s", name, name, target)
		}
	}

	return nil
}
