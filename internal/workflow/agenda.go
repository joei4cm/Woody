// Package workflow produces local deliverables independently of the coding
// workspace. Input is always an explicit, editable snapshot.
package workflow

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type Event struct {
	Start, End time.Time
	Title      string
}

// Local wall times float in the importing calendar. Never invent a date,
// roll an end time into tomorrow, or silently skip unrecognized lines.
func Agenda(text string) ([]Event, int) {
	var events []Event
	for i, line := range strings.Split(text, "\n") {
		s := strings.TrimSpace(line)
		if s == "" {
			continue
		}
		s = strings.TrimPrefix(s, "- ")
		if len(s) < 24 || s[16] != '-' || s[22] != ' ' || len(events) >= 200 {
			return nil, i + 1
		}
		start, err := time.Parse("2006-01-02 15:04", s[:16])
		end, err2 := time.Parse("2006-01-02 15:04", s[:11]+s[17:22])
		title := strings.TrimSpace(s[23:])
		if err != nil || err2 != nil || start.Year() < 1 || !end.After(start) || title == "" || !utf8.ValidString(title) || strings.IndexFunc(title, unicode.IsControl) >= 0 {
			return nil, i + 1
		}
		events = append(events, Event{start, end, title})
	}
	if len(events) == 0 {
		return nil, 1
	}
	return events, 0
}

func Calendar(events []Event, now time.Time) []byte {
	var b strings.Builder
	line := func(text string) {
		// RFC 5545 folds at 75 octets without splitting UTF-8 sequences.
		for len(text) > 75 {
			n := 75
			for !utf8.RuneStart(text[n]) {
				n--
			}
			b.WriteString(text[:n] + "\r\n")
			text = " " + text[n:]
		}
		b.WriteString(text + "\r\n")
	}
	escape := strings.NewReplacer("\\", "\\\\", ";", "\\;", ",", "\\,", "\r", "", "\n", "\\n")
	line("BEGIN:VCALENDAR")
	line("VERSION:2.0")
	line("PRODID:-//Woody//Agenda//EN")
	const layout = "20060102T150405"
	for _, e := range events {
		line("BEGIN:VEVENT")
		line(fmt.Sprintf("UID:%x@woody.local", sha256.Sum256([]byte(e.Start.Format(layout)+"/"+e.End.Format(layout)+"/"+e.Title))))
		line("DTSTAMP:" + now.UTC().Format(layout) + "Z")
		line("DTSTART:" + e.Start.Format(layout))
		line("DTEND:" + e.End.Format(layout))
		line("SUMMARY:" + escape.Replace(e.Title))
		line("END:VEVENT")
	}
	line("END:VCALENDAR")
	return []byte(b.String())
}
