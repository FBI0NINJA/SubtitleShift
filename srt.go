package main

// Reading, retiming and writing SubRip (.srt) subtitle files.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Cue is one subtitle block: a time range and the lines shown during it.
type Cue struct {
	StartMS int64
	EndMS   int64
	Text    []string
	Extra   string // position settings that follow the end time, kept as written
}

// Subtitle is a parsed file, with the details needed to write it back the same way.
type Subtitle struct {
	Cues  []Cue
	BOM   bool
	CRLF  bool
	Trail bool // the file ended with a blank line
}

var timingLine = regexp.MustCompile(`^\s*(\d+):(\d{2}):(\d{2})[,.](\d{1,3})\s*-->\s*(\d+):(\d{2}):(\d{2})[,.](\d{1,3})(.*)$`)
var indexLine = regexp.MustCompile(`^\s*\d+\s*$`)

// Parse reads a SubRip file. It accepts both comma and dot decimals, an
// optional byte order mark and either line ending.
func Parse(data []byte) (*Subtitle, error) {
	sub := &Subtitle{}
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		sub.BOM = true
		data = data[3:]
	}
	text := string(data)
	sub.CRLF = strings.Contains(text, "\r\n")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	if strings.HasSuffix(text, "\n") {
		sub.Trail = true
	}
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); {
		if strings.TrimSpace(lines[i]) == "" {
			i++
			continue
		}
		start := i
		m := timingLine.FindStringSubmatch(lines[i])
		if m == nil && i+1 < len(lines) && indexLine.MatchString(lines[i]) {
			m = timingLine.FindStringSubmatch(lines[i+1])
			start = i + 1
		}
		if m == nil {
			// A line that is not a cue header: skip it rather than fail the whole file.
			i++
			continue
		}
		cue := Cue{
			StartMS: ms(m[1], m[2], m[3], m[4]),
			EndMS:   ms(m[5], m[6], m[7], m[8]),
			Extra:   strings.TrimRight(m[9], " \t"),
		}
		i = start + 1
		for i < len(lines) && strings.TrimSpace(lines[i]) != "" {
			cue.Text = append(cue.Text, lines[i])
			i++
		}
		sub.Cues = append(sub.Cues, cue)
	}
	if len(sub.Cues) == 0 {
		return nil, errors.New("no subtitle cues found")
	}
	return sub, nil
}

func ms(h, m, s, frac string) int64 {
	hh, _ := strconv.ParseInt(h, 10, 64)
	mm, _ := strconv.ParseInt(m, 10, 64)
	ss, _ := strconv.ParseInt(s, 10, 64)
	f := frac
	for len(f) < 3 {
		f += "0"
	}
	fff, _ := strconv.ParseInt(f[:3], 10, 64)
	return ((hh*60+mm)*60+ss)*1000 + fff
}

// Stamp formats milliseconds as HH:MM:SS,mmm.
func Stamp(v int64) string {
	if v < 0 {
		v = 0
	}
	h := v / 3600000
	v -= h * 3600000
	m := v / 60000
	v -= m * 60000
	s := v / 1000
	fff := v % 1000
	return fmt.Sprintf("%02d:%02d:%02d,%03d", h, m, s, fff)
}

// Retime multiplies every time by scale and then adds offsetMS. Cues that end
// at or before zero are dropped when dropNegative is set; otherwise their times
// are clamped to zero. It returns how many cues were dropped.
func (s *Subtitle) Retime(scale float64, offsetMS int64, dropNegative bool) int {
	if scale <= 0 {
		scale = 1
	}
	kept := make([]Cue, 0, len(s.Cues))
	dropped := 0
	for _, c := range s.Cues {
		start := round(float64(c.StartMS)*scale) + offsetMS
		end := round(float64(c.EndMS)*scale) + offsetMS
		if end <= 0 {
			if dropNegative {
				dropped++
				continue
			}
			start, end = 0, 0
		}
		if start < 0 {
			start = 0
		}
		c.StartMS, c.EndMS = start, end
		kept = append(kept, c)
	}
	s.Cues = kept
	return dropped
}

func round(v float64) int64 {
	if v < 0 {
		return -int64(-v + 0.5)
	}
	return int64(v + 0.5)
}

// Render writes the file back with sequential cue numbers.
func (s *Subtitle) Render() []byte {
	var b strings.Builder
	for i, c := range s.Cues {
		b.WriteString(strconv.Itoa(i + 1))
		b.WriteString("\n")
		b.WriteString(Stamp(c.StartMS))
		b.WriteString(" --> ")
		b.WriteString(Stamp(c.EndMS))
		if c.Extra != "" {
			b.WriteString(c.Extra)
		}
		b.WriteString("\n")
		for _, line := range c.Text {
			b.WriteString(line)
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}
	out := b.String()
	if !s.Trail && strings.HasSuffix(out, "\n\n") {
		out = strings.TrimSuffix(out, "\n")
	}
	if s.CRLF {
		out = strings.ReplaceAll(out, "\n", "\r\n")
	}
	if s.BOM {
		out = "\ufeff" + out
	}
	return []byte(out)
}

// FileInfo describes one subtitle file found on disk.
type FileInfo struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	Cues  int    `json:"cues"`
	First string `json:"first"`
	Last  string `json:"last"`
	Error string `json:"error,omitempty"`
}

// Scan finds .srt files in root, leaving out files whose names end with one of
// the given suffixes, so a second run does not pick up its own output.
func Scan(root string, recursive bool, skip ...string) ([]FileInfo, error) {
	skipped := func(name string) bool {
		lower := strings.ToLower(name)
		base := strings.TrimSuffix(lower, strings.ToLower(filepath.Ext(lower)))
		for _, suf := range skip {
			if suf == "" {
				continue
			}
			s := strings.ToLower(suf)
			if strings.HasSuffix(lower, s) || strings.HasSuffix(base, s) {
				return true
			}
		}
		return false
	}
	root = strings.TrimSpace(root)
	if root == "" {
		return nil, errors.New("enter a folder or a file")
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("cannot open %s", root)
	}
	var paths []string
	if info.IsDir() {
		if recursive {
			filepath.Walk(root, func(p string, fi os.FileInfo, err error) error {
				if err == nil && !fi.IsDir() && isSRT(p) && !skipped(fi.Name()) {
					paths = append(paths, p)
				}
				return nil
			})
		} else {
			entries, err := os.ReadDir(root)
			if err != nil {
				return nil, fmt.Errorf("cannot read %s", root)
			}
			for _, e := range entries {
				if !e.IsDir() && isSRT(e.Name()) && !skipped(e.Name()) {
					paths = append(paths, filepath.Join(root, e.Name()))
				}
			}
		}
	} else if isSRT(root) && !skipped(filepath.Base(root)) {
		paths = append(paths, root)
	}
	if len(paths) == 0 {
		return nil, errors.New("no .srt files found there")
	}
	sort.Strings(paths)
	out := make([]FileInfo, 0, len(paths))
	for _, p := range paths {
		fi := FileInfo{Path: p, Name: filepath.Base(p)}
		if st, err := os.Stat(p); err == nil {
			fi.Size = st.Size()
		}
		data, err := os.ReadFile(p)
		if err != nil {
			fi.Error = "cannot read the file"
			out = append(out, fi)
			continue
		}
		sub, err := Parse(data)
		if err != nil {
			fi.Error = "no cues found"
			out = append(out, fi)
			continue
		}
		fi.Cues = len(sub.Cues)
		fi.First = Stamp(sub.Cues[0].StartMS)
		fi.Last = Stamp(sub.Cues[len(sub.Cues)-1].EndMS)
		out = append(out, fi)
	}
	return out, nil
}

func isSRT(p string) bool {
	return strings.EqualFold(filepath.Ext(p), ".srt")
}

// Options is one batch run.
type Options struct {
	Root         string  `json:"root"`
	Recursive    bool    `json:"recursive"`
	Scale        float64 `json:"scale"`
	OffsetMS     int64   `json:"offsetMs"`
	DropNegative bool    `json:"dropNegative"`
	Mode         string  `json:"mode"` // "copy" or "overwrite"
	Suffix       string  `json:"suffix"`
	DryRun       bool    `json:"dryRun"`
}

// FileResult is what happened to one file.
type FileResult struct {
	Name    string `json:"name"`
	Out     string `json:"out"`
	Cues    int    `json:"cues"`
	Dropped int    `json:"dropped"`
	Backup  string `json:"backup,omitempty"`
	Error   string `json:"error,omitempty"`
}

func (o *Options) normalise() {
	if o.Scale <= 0 {
		o.Scale = 1
	}
	if o.Suffix == "" {
		o.Suffix = ".shifted"
	}
	if o.Mode != "overwrite" {
		o.Mode = "copy"
	}
}

// Apply retimes every file the options point at and writes the results.
func Apply(o Options) ([]FileResult, error) {
	o.normalise()
	files, err := Scan(o.Root, o.Recursive, ".bak", o.Suffix)
	if err != nil {
		return nil, err
	}
	results := make([]FileResult, 0, len(files))
	for _, f := range files {
		r := FileResult{Name: f.Name}
		if f.Error != "" {
			r.Error = f.Error
			results = append(results, r)
			continue
		}
		data, err := os.ReadFile(f.Path)
		if err != nil {
			r.Error = "cannot read the file"
			results = append(results, r)
			continue
		}
		sub, err := Parse(data)
		if err != nil {
			r.Error = "no cues found"
			results = append(results, r)
			continue
		}
		r.Cues = len(sub.Cues)
		r.Dropped = sub.Retime(o.Scale, o.OffsetMS, o.DropNegative)
		if o.DryRun {
			results = append(results, r)
			continue
		}
		out := sub.Render()
		dir := filepath.Dir(f.Path)
		base := strings.TrimSuffix(filepath.Base(f.Path), filepath.Ext(f.Path))
		target := f.Path
		if o.Mode == "copy" {
			target = filepath.Join(dir, base+o.Suffix+".srt")
		} else {
			backup := filepath.Join(dir, base+".srt.bak")
			if err := os.WriteFile(backup, data, 0o644); err != nil {
				r.Error = "cannot write the backup"
				results = append(results, r)
				continue
			}
			r.Backup = filepath.Base(backup)
		}
		if err := os.WriteFile(target, out, 0o644); err != nil {
			r.Error = "cannot write the file"
			results = append(results, r)
			continue
		}
		r.Out = filepath.Base(target)
		results = append(results, r)
	}
	return results, nil
}
