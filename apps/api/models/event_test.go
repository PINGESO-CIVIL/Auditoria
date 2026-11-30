package models

import "testing"

func TestIsValidLogLevel(t *testing.T) {
	valid := []string{LevelDebug, LevelInfo, LevelWarn, LevelError, LevelFatal}
	for _, lvl := range valid {
		if !IsValidLogLevel(lvl) {
			t.Errorf("esperaba nivel válido para %q", lvl)
		}
	}

	invalid := []string{"", "INFO", "trace", "critical"}
	for _, lvl := range invalid {
		if IsValidLogLevel(lvl) {
			t.Errorf("esperaba nivel inválido para %q", lvl)
		}
	}
}

func TestIsValidTimelineInterval(t *testing.T) {
	valid := []string{
		IntervalMinute,
		IntervalFiveMinutes,
		IntervalFifteenMinutes,
		IntervalHour,
		IntervalDay,
	}
	for _, iv := range valid {
		if !IsValidTimelineInterval(iv) {
			t.Errorf("esperaba intervalo válido para %q", iv)
		}
	}

	for _, iv := range []string{"", "week", "second"} {
		if IsValidTimelineInterval(iv) {
			t.Errorf("esperaba intervalo inválido para %q", iv)
		}
	}
}

func TestIsValidTimelineGroupBy(t *testing.T) {
	for _, g := range []string{GroupByNone, GroupByLevel, GroupByService} {
		if !IsValidTimelineGroupBy(g) {
			t.Errorf("esperaba group_by válido para %q", g)
		}
	}

	for _, g := range []string{"", "event_type", "user"} {
		if IsValidTimelineGroupBy(g) {
			t.Errorf("esperaba group_by inválido para %q", g)
		}
	}
}
