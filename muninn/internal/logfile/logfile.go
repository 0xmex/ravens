// Package logfile reads Arma Reforger log files (console.log, script.log, error.log) line by line.
//
// A log file starts with a header that gives the local start time and the same moment in UTC:
//
//	Log /path/console.log started at 2026-12-05 17:47:22 (2026-12-05 16:47:22 UTC)
//
// Each entry line has an optional timestamp (depends on the -logTime start parameter), an indentation that marks
// nesting, a channel, an optional level and the text:
//
//	17:47:22.605 ENGINE       : CLI Params: ...                 (default, -logTime missing)
//	2026-12-05 17:47:22.605  SCRIPT    (W): @"Scripts/..."     (-logTime datetime)
//	ENGINE       : ...                                          (-logTime none)
//
// Timestamps are local server time. The reader converts them to absolute times using the offset from the header.
package logfile

import (
	"bufio"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// TimeFormat says which timestamp format the lines of a file use.
type TimeFormat int

const (
	FormatUnknown  TimeFormat = iota // no entry line seen yet
	FormatTime                       // HH:MM:SS.mmm, the default
	FormatDateTime                   // YYYY-MM-DD HH:MM:SS.mmm, -logTime datetime
	FormatNone                       // no timestamp, -logTime none
)

func (f TimeFormat) String() string {
	switch f {
	case FormatTime:
		return "time"
	case FormatDateTime:
		return "datetime"
	case FormatNone:
		return "none"
	}
	return "unknown"
}

// Header is the "Log ... started at ..." line at the top of a file.
type Header struct {
	Found bool
	Path  string    // path as written by the engine
	Start time.Time // start of the log, in the server's local zone (fixed offset)
}

// Offset returns the server's UTC offset taken from the header, or 0 when no header was found.
func (h Header) Offset() time.Duration {
	if !h.Found {
		return 0
	}
	_, sec := h.Start.Zone()
	return time.Duration(sec) * time.Second
}

// Entry is one log line.
type Entry struct {
	LineNo int
	// HasTime is false for -logTime none and for lines that do not follow the entry format.
	HasTime bool
	// Time is the absolute time of the line in the server's local zone. Use Time.UnixMilli() for Unix milliseconds
	// and Time.Format("15:04:05.000") for the server time shown in the log. Only valid when HasTime is true. With
	// the default format and no header, the date is unknown and set to 0000-01-01.
	Time    time.Time
	Depth   int    // indentation level (leading spaces before the channel)
	Channel string // ENGINE, SCRIPT, DEFAULT, ...; empty if the line does not follow the entry format
	Level   byte   // 'W', 'E', 'F', ... or 0 for none
	Text    string // message after "<channel> (<level>): ", or the whole line if Channel is empty
}

var (
	headerRe = regexp.MustCompile(`^Log (.*) started at (\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}) \((\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}) UTC\)$`)
	// timestamp (optional date), one separator space, indentation, channel, optional level, colon, text
	entryRe = regexp.MustCompile(`^(?:(?:(\d{4}-\d{2}-\d{2}) )?(\d{2}):(\d{2}):(\d{2})\.(\d{3}) )?( *)([A-Z][A-Z0-9_]*) *(?:\(([A-Z])\))? *: ?(.*)$`)
)

const (
	headerLayout = "2006-01-02 15:04:05"
	dateLayout   = "2006-01-02"
	// A clock that goes back by more than this between two lines means the date changed (default format only).
	// Lines from different threads can be a few milliseconds out of order, which must not count as a new day.
	rolloverThreshold = 12 * time.Hour
)

// Reader reads entries from one log file.
type Reader struct {
	sc     *bufio.Scanner
	lineNo int
	header Header
	format TimeFormat
	zone   *time.Location
	day    time.Time     // current date for the default format (midnight, local zone)
	last   time.Duration // clock of the previous timestamped line, default format
	seen   bool          // a timestamped line in the default format was seen
}

// NewReader returns a reader for one log file.
func NewReader(r io.Reader) *Reader {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	return &Reader{sc: sc, zone: time.UTC}
}

// Header returns the file header. It is filled once the header line was read, which happens before the first entry.
func (r *Reader) Header() Header { return r.header }

// Format returns the timestamp format of the first entry line read so far.
func (r *Reader) Format() TimeFormat { return r.format }

// Next returns the next entry. It skips the header block and empty lines. It returns io.EOF at the end.
func (r *Reader) Next() (Entry, error) {
	for r.sc.Scan() {
		r.lineNo++
		line := strings.TrimRight(r.sc.Text(), "\r")
		if r.lineNo == 1 {
			line = strings.TrimPrefix(line, "\ufeff")
		}
		if line == "" || strings.HasPrefix(line, "-----") {
			continue
		}
		if !r.header.Found {
			if m := headerRe.FindStringSubmatch(line); m != nil {
				r.setHeader(m)
				continue
			}
		}
		return r.parse(line), nil
	}
	if err := r.sc.Err(); err != nil {
		return Entry{}, err
	}
	return Entry{}, io.EOF
}

func (r *Reader) setHeader(m []string) {
	local, err1 := time.Parse(headerLayout, m[2])
	utc, err2 := time.Parse(headerLayout, m[3])
	if err1 != nil || err2 != nil {
		return
	}
	offset := local.Sub(utc)
	r.zone = time.FixedZone("server", int(offset/time.Second))
	start := time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), local.Minute(), local.Second(), 0, r.zone)
	r.header = Header{Found: true, Path: m[1], Start: start}
	r.day = time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, r.zone)
}

func (r *Reader) parse(line string) Entry {
	e := Entry{LineNo: r.lineNo}
	m := entryRe.FindStringSubmatch(line)
	if m == nil {
		e.Text = line
		return e
	}
	e.Depth = len(m[6])
	e.Channel = m[7]
	if m[8] != "" {
		e.Level = m[8][0]
	}
	e.Text = m[9]

	if m[2] == "" {
		r.setFormat(FormatNone)
		return e
	}
	clock := time.Duration(atoi(m[2]))*time.Hour + time.Duration(atoi(m[3]))*time.Minute +
		time.Duration(atoi(m[4]))*time.Second + time.Duration(atoi(m[5]))*time.Millisecond
	e.HasTime = true
	if m[1] != "" {
		r.setFormat(FormatDateTime)
		d, err := time.ParseInLocation(dateLayout, m[1], r.zone)
		if err != nil {
			e.HasTime = false
			return e
		}
		e.Time = d.Add(clock)
		return e
	}
	r.setFormat(FormatTime)
	if r.seen && r.last-clock > rolloverThreshold {
		r.day = r.day.AddDate(0, 0, 1)
	}
	r.seen = true
	r.last = clock
	if r.day.IsZero() {
		r.day = time.Date(0, 1, 1, 0, 0, 0, 0, r.zone)
	}
	e.Time = r.day.Add(clock)
	return e
}

func (r *Reader) setFormat(f TimeFormat) {
	if r.format == FormatUnknown {
		r.format = f
	}
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
