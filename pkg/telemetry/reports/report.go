package reports

import "time"

const (
	PeriodDaily   = "daily"
	PeriodWeekly  = "weekly"
	PeriodMonthly = "monthly"
)

type Report struct {
	ID         int64       `json:"id"`
	Router     string      `json:"router"`
	Period     string      `json:"period"`
	Start      time.Time   `json:"start"`
	End        time.Time   `json:"end"`
	Sampling   int         `json:"sampling"`
	Totals     Totals      `json:"totals"`
	Previous   *Totals     `json:"previous,omitempty" validate:"optional"`
	Families   []Family    `json:"families"`
	Watches    []Watch     `json:"watches"`
	Speakers   []Speaker   `json:"speakers"`
	Interfaces []Interface `json:"interfaces"`
	Pairs      []Pair      `json:"pairs"`
	Services   []Service   `json:"services"`
}

type Totals struct {
	Bytes    uint64    `json:"bytes"`
	Packets  uint64    `json:"packets"`
	Speakers int       `json:"speakers"`
	PeakBps  float64   `json:"peak_bps"`
	PeakAt   time.Time `json:"peak_at"`
}

type Family struct {
	Family int    `json:"family"`
	Bytes  uint64 `json:"bytes"`
}

type Speaker struct {
	Address string `json:"address"`
	Name    string `json:"name,omitempty" validate:"optional"`
	Sent    uint64 `json:"sent"`
	Recv    uint64 `json:"recv"`
}

type Interface struct {
	Name string `json:"name"`
	In   uint64 `json:"in"`
	Out  uint64 `json:"out"`
}

type Pair struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Bytes uint64 `json:"bytes"`
}

type Service struct {
	Proto uint8  `json:"proto"`
	Port  uint16 `json:"port"`
	Bytes uint64 `json:"bytes"`
}

type Watch struct {
	Name         string      `json:"name"`
	Interface    string      `json:"interface"`
	Peer         string      `json:"peer,omitempty" validate:"optional"`
	Forward      uint64      `json:"forward"`
	Reverse      uint64      `json:"reverse"`
	Previous     uint64      `json:"previous"`
	PeakBps      float64     `json:"peak_bps"`
	PeakAt       time.Time   `json:"peak_at"`
	Percentile   int         `json:"percentile"`
	PctIn        float64     `json:"percentile_in_bps"`
	PctOut       float64     `json:"percentile_out_bps"`
	Speakers     []Speaker   `json:"speakers"`
	LimitMbps    int         `json:"limit_mbps,omitempty" validate:"optional"`
	LimitReached bool        `json:"limit_reached,omitempty" validate:"optional"`
	Thresholds   []Threshold `json:"thresholds,omitempty" validate:"optional"`
}

type Threshold struct {
	Percent int     `json:"percent"`
	Bps     float64 `json:"bps"`
	Reached bool    `json:"reached"`
}

func (s Speaker) Total() uint64 {
	return s.Sent + s.Recv
}

func (w Watch) Total() uint64 {
	return w.Forward + w.Reverse
}

func (i Interface) Total() uint64 {
	return i.In + i.Out
}

func (w Watch) Billed() float64 {
	return max(w.PctIn, w.PctOut)
}

func (w Watch) LimitBps() float64 {
	return float64(w.LimitMbps) * 1e6
}
