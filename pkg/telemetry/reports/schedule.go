package reports

import "time"

type Window struct {
	Period string
	Start  time.Time
	End    time.Time
}

func dayStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func weekStart(t time.Time) time.Time {
	day := dayStart(t)
	offset := (int(day.Weekday()) + 6) % 7
	return day.AddDate(0, 0, -offset)
}

func monthStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
}

func LastComplete(period string, now time.Time) Window {
	switch period {
	case PeriodWeekly:
		end := weekStart(now)
		return Window{Period: period, Start: end.AddDate(0, 0, -7), End: end}
	case PeriodMonthly:
		end := monthStart(now)
		return Window{Period: period, Start: end.AddDate(0, -1, 0), End: end}
	default:
		end := dayStart(now)
		return Window{Period: PeriodDaily, Start: end.AddDate(0, 0, -1), End: end}
	}
}

func PreviousStart(period string, start time.Time) time.Time {
	switch period {
	case PeriodWeekly:
		return start.AddDate(0, 0, -7)
	case PeriodMonthly:
		return start.AddDate(0, -1, 0)
	default:
		return start.AddDate(0, 0, -1)
	}
}

func MonthToDate(now time.Time) Window {
	return Window{Period: PeriodMonthly, Start: monthStart(now), End: now}
}

func Due(periods []string, hour int, now time.Time) []Window {
	if now.Hour() < hour {
		return nil
	}

	var due []Window
	for _, period := range periods {
		due = append(due, LastComplete(period, now))
	}

	return due
}
