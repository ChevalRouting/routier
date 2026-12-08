package mail

import (
	"bytes"
	"embed"
	"fmt"
	htmltemplate "html/template"
	"strings"
	texttemplate "text/template"
)

//go:embed templates/*
var templates embed.FS

var (
	htmlLayout = htmltemplate.Must(htmltemplate.New("layout.html.tmpl").Funcs(htmltemplate.FuncMap{"percent": percent}).ParseFS(templates, "templates/layout.html.tmpl"))
	textLayout = texttemplate.Must(texttemplate.New("layout.txt.tmpl").Funcs(texttemplate.FuncMap{"upper": strings.ToUpper, "row": textRow}).ParseFS(templates, "templates/layout.txt.tmpl"))
)

const (
	TrendUp   = "up"
	TrendDown = "down"

	AlertCritical = "critical"
	AlertWarning  = "warning"
	AlertOK       = "ok"
)

type Email struct {
	Subject   string
	Preheader string
	Title     string
	Context   string
	Blocks    []Block
	Footer    string
	Links     []Link
}

type Block struct {
	Kicker  string
	Heading string
	Text    []string
	Alert   *Alert
	Stats   []Stat
	Facts   []Fact
	Table   *Table
	Action  *Link
	Note    string
}

type Stat struct {
	Value  string
	Label  string
	Change string
	Trend  string
}

type Fact struct {
	Label string
	Value string
}

type Table struct {
	Columns []string
	Rows    []Row
}

type Row struct {
	Label  string
	Detail string
	Values []string
	Share  float64
}

type Alert struct {
	Level string
	Tag   string
	Text  string
}

type Link struct {
	Label string
	URL   string
}

func (s Stat) ChangeColor() string {
	switch s.Trend {
	case TrendUp:
		return "#1c7c54"
	case TrendDown:
		return "#c01c28"
	default:
		return "#77767b"
	}
}

func (a Alert) Colors() alertColors {
	switch a.Level {
	case AlertCritical:
		return alertColors{Background: "#fdecec", Text: "#5c1219", Tag: "#c01c28"}
	case AlertOK:
		return alertColors{Background: "#e8f6ee", Text: "#0f3d27", Tag: "#1c7c54"}
	default:
		return alertColors{Background: "#fdf3e1", Text: "#4d3300", Tag: "#c66b00"}
	}
}

type alertColors struct {
	Background string
	Text       string
	Tag        string
}

func percent(share float64) string {
	return fmt.Sprintf("%.0f%%", min(max(share, 0), 1)*100)
}

func textRow(row Row) string {
	parts := append([]string{row.Label}, row.Values...)
	line := "- " + strings.Join(parts, "  ")
	if row.Detail != "" {
		line += " (" + row.Detail + ")"
	}

	return line
}

func Render(email Email, to string) (Message, error) {
	var html, text bytes.Buffer
	if err := htmlLayout.Execute(&html, email); err != nil {
		return Message{}, err
	}

	if err := textLayout.Execute(&text, email); err != nil {
		return Message{}, err
	}

	return Message{To: to, Subject: email.Subject, Body: strings.TrimSpace(text.String()) + "\n", HTML: html.String()}, nil
}
