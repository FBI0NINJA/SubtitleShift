package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sample = "1\r\n00:00:01,000 --> 00:00:03,500\r\nHello there.\r\n\r\n" +
	"2\r\n00:00:04,250 --> 00:00:06,000\r\nSecond line\r\nwith two rows.\r\n\r\n" +
	"3\r\n01:02:03,004 --> 01:02:05,999\r\nLast one.\r\n\r\n"

func TestParseCounts(t *testing.T) {
	sub, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	if len(sub.Cues) != 3 {
		t.Fatalf("cues = %d, want 3", len(sub.Cues))
	}
	if got := Stamp(sub.Cues[0].StartMS); got != "00:00:01,000" {
		t.Fatalf("first start = %s", got)
	}
	if got := Stamp(sub.Cues[2].EndMS); got != "01:02:05,999" {
		t.Fatalf("last end = %s", got)
	}
	if len(sub.Cues[1].Text) != 2 || sub.Cues[1].Text[1] != "with two rows." {
		t.Fatalf("text not kept: %#v", sub.Cues[1].Text)
	}
	if !sub.CRLF {
		t.Fatal("CRLF not detected")
	}
}

func TestRoundTripKeepsFile(t *testing.T) {
	sub, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	sub.Retime(1, 0, true)
	if got := string(sub.Render()); got != sample {
		t.Fatalf("round trip changed the file:\n%q\nwant\n%q", got, sample)
	}
}

func TestShiftForward(t *testing.T) {
	sub, _ := Parse([]byte(sample))
	sub.Retime(1, 1500, true)
	out := string(sub.Render())
	if !strings.Contains(out, "00:00:02,500 --> 00:00:05,000") {
		t.Fatalf("first cue not shifted:\n%s", out)
	}
	if !strings.Contains(out, "00:00:05,750 --> 00:00:07,500") {
		t.Fatalf("second cue not shifted:\n%s", out)
	}
	if !strings.Contains(out, "01:02:04,504 --> 01:02:07,499") {
		t.Fatalf("last cue not shifted:\n%s", out)
	}
}

func TestShiftBackDropsAndRenumbers(t *testing.T) {
	sub, _ := Parse([]byte(sample))
	dropped := sub.Retime(1, -4000, true)
	if dropped != 1 {
		t.Fatalf("dropped = %d, want 1", dropped)
	}
	out := string(sub.Render())
	if strings.Contains(out, "Hello there.") {
		t.Fatal("a cue that ends before zero should be dropped")
	}
	if !strings.HasPrefix(out, "1\r\n00:00:00,250 --> 00:00:02,000") {
		t.Fatalf("remaining cue not renumbered from 1:\n%q", out)
	}
}

func TestShiftBackClamps(t *testing.T) {
	sub, _ := Parse([]byte(sample))
	dropped := sub.Retime(1, -3000, false)
	if dropped != 0 {
		t.Fatalf("dropped = %d, want 0 when clamping", dropped)
	}
	if got := Stamp(sub.Cues[0].StartMS); got != "00:00:00,000" {
		t.Fatalf("start = %s, want 00:00:00,000", got)
	}
}

func TestScalePAL(t *testing.T) {
	sub, _ := Parse([]byte("1\n00:01:00,000 --> 00:01:02,000\nA\n\n"))
	sub.Retime(25.0/23.976, 0, true)
	// 60000 * 1.042709 = 62562.5 ms, rounded to 62563
	if got := Stamp(sub.Cues[0].StartMS); got != "00:01:02,563" {
		t.Fatalf("scaled start = %s, want 00:01:02,563", got)
	}
}

func TestBOMAndPositionSettings(t *testing.T) {
	in := "\ufeff1\n00:00:01,000 --> 00:00:02,000 X1:0 X2:100 Y1:0 Y2:20\nHi\n\n"
	sub, err := Parse([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if sub.Cues[0].Extra != " X1:0 X2:100 Y1:0 Y2:20" {
		t.Fatalf("extra = %q", sub.Cues[0].Extra)
	}
	if !sub.BOM {
		t.Fatal("BOM not detected")
	}
	out := string(sub.Render())
	if !strings.HasPrefix(out, "\ufeff1\n00:00:01,000 --> 00:00:02,000 X1:0 X2:100 Y1:0 Y2:20\nHi") {
		t.Fatalf("settings or BOM lost:\n%q", out)
	}
}

func TestDotDecimals(t *testing.T) {
	sub, err := Parse([]byte("1\n00:00:01.500 --> 00:00:02.750\nHi\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := Stamp(sub.Cues[0].StartMS); got != "00:00:01,500" {
		t.Fatalf("start = %s", got)
	}
}

func TestBadInput(t *testing.T) {
	if _, err := Parse([]byte("nothing here")); err == nil {
		t.Fatal("expected an error for a file without cues")
	}
}

func writeTemp(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestScanAndApplyCopy(t *testing.T) {
	dir := t.TempDir()
	writeTemp(t, dir, "a.srt", sample)
	writeTemp(t, dir, "b.SRT", "1\n00:00:02,000 --> 00:00:03,000\nB\n\n")
	writeTemp(t, dir, "notes.txt", "ignore me")

	files, err := Scan(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("scanned %d files, want 2", len(files))
	}

	res, err := Apply(Options{Root: dir, OffsetMS: 500, Mode: "copy", DropNegative: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 || res[0].Error != "" {
		t.Fatalf("results: %#v", res)
	}
	out, err := os.ReadFile(filepath.Join(dir, "a.shifted.srt"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "00:00:01,500 --> 00:00:04,000") {
		t.Fatalf("shifted file wrong:\n%s", out)
	}
	orig, _ := os.ReadFile(filepath.Join(dir, "a.srt"))
	if string(orig) != sample {
		t.Fatal("copy mode must not touch the original")
	}
}

func TestApplyOverwriteKeepsBackup(t *testing.T) {
	dir := t.TempDir()
	writeTemp(t, dir, "a.srt", sample)
	if _, err := Apply(Options{Root: dir, OffsetMS: -1000, Mode: "overwrite", DropNegative: true}); err != nil {
		t.Fatal(err)
	}
	bak, err := os.ReadFile(filepath.Join(dir, "a.srt.bak"))
	if err != nil || string(bak) != sample {
		t.Fatalf("backup missing or wrong: %v", err)
	}
	now, _ := os.ReadFile(filepath.Join(dir, "a.srt"))
	if string(now) == sample {
		t.Fatal("overwrite mode should change the file")
	}
}

func TestScanRecursive(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "season1")
	os.MkdirAll(sub, 0o755)
	writeTemp(t, sub, "e1.srt", sample)
	writeTemp(t, dir, "e0.srt", sample)
	files, err := Scan(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("recursive scan found %d, want 2", len(files))
	}
}

func TestScanSkipsOwnOutput(t *testing.T) {
	dir := t.TempDir()
	writeTemp(t, dir, "a.srt", sample)
	writeTemp(t, dir, "a.shifted.srt", sample)
	writeTemp(t, dir, "a.srt.bak", sample)
	files, err := Scan(dir, false, ".bak", ".shifted")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Name != "a.srt" {
		t.Fatalf("scan kept the wrong files: %#v", files)
	}
}
