# SubtitleShift

**Retime .srt subtitles for a whole folder at once. Windows program.**
إنشاء أحمد سيد

<p align="center">
  <img src="docs/screenshot-main.png" width="620" alt="SubtitleShift window">
</p>

## What it does

- Point it at a folder (or a single file) and it lists every `.srt` inside with its cue count and time range.
- Move every cue by the same amount: type a number of seconds or tap a preset from −5 s to +5 s. A minus sign moves the subtitles earlier.
- Or retime for a frame rate change (23.976 ↔ 25, 24 ↔ 25) for subtitles that drift further away from the picture as the episode plays.
- The preview shows the first cues before and after, so you see what you are about to write.
- Cues that would end before 00:00 are dropped, and the rest are renumbered.
- Writes new files next to the originals (`movie.srt` → `movie.shifted.srt`), or replaces the originals and keeps a `.bak` copy of each.
- "Include subfolders" handles a whole season in one go.
- Works on Arabic and other right-to-left subtitles: the text is copied exactly, only the times change.

<p align="center">
  <img src="docs/screenshot-report.png" width="620" alt="After shifting three files">
</p>

## How to run it

1. Download `SubtitleShift.exe` from the [Releases](../../releases) page.
2. Double-click it. A window opens in your browser and stays as long as you use it.

The program is one file with no installer and no dependencies. It starts a small server on `127.0.0.1` that only this program can start, and it stops itself after 45 minutes of no use or when you press Quit.

You can also drop a folder on `SubtitleShift.exe` to open it with that folder already loaded.

## From the command line

```
SubtitleShift.exe -in "D:\Subs\Season 1" -shift 1500 -recursive
SubtitleShift.exe -in "D:\Subs" -scale 1.042709 -mode overwrite
SubtitleShift.exe -in "D:\Subs\episode01.srt" -shift -0.5
```

| Flag | Meaning |
|------|---------|
| `-in` | file or folder to work on (without it, the window opens) |
| `-shift` | milliseconds to move, can be negative (`-shift -2500`) |
| `-scale` | speed factor, `1.042709` for 23.976 → 25 fps |
| `-recursive` | include subfolders |
| `-mode` | `copy` (default) or `overwrite` |
| `-suffix` | suffix for the new file in copy mode, default `.shifted` |
| `-drop` | drop cues that end before zero, default `true` |

## Files

```
main.go               the window, the local server and the command line
srt.go                reading, retiming and writing .srt files
srt_test.go           tests for the parser and the retimer
index.html            the interface (embedded into the program)
platform_windows.go   hides the console and opens the browser
platform_other.go     the same functions for other systems
```

## Build

Needs Go 1.21 or newer.

```
go build -o SubtitleShift.exe .
```

On Windows that gives a normal `.exe`. To run the tests:

```
go test ./...
```

## What was tested

- The reading and retiming code has unit tests: a file with Windows line endings and a byte order mark, shifting forward and back, dropping cues that fall before zero, renumbering after a drop, frame-rate scaling with rounding, position settings kept exactly as written, dot instead of comma decimals, and both output modes including the `.bak` copy.
- The same source was built and run as a Linux program: a folder with three sample files (two English, one Arabic) was scanned, previewed and shifted in copy and overwrite mode, and the written files were read back and checked by hand.
- The `SubtitleShift.exe` file is built from that source, but it was **not run on a Windows machine** by the author. If it does not start for you, please open an issue with your Windows version.

---

## بالعربي

**تعديل توقيت ملفات الترجمة .srt لمجلد كامل مرة واحدة. برنامج ويندوز.**
إنشاء أحمد سيد

- تختار المجلد أو ملف واحد، فيعرض كل ملفات srt وعدد جملها ووقتها.
- تحرك كل الجمل بمقدار واحد: تكتب الثواني أو تضغط زر من −5 إلى +5 ثانية، والإشارة السالبة تقدّم الترجمة.
- أو تعدّل التوقيت لتغيّر سرعة الفيلم (23.976 مع 25)، للترجمة اللي بتتأخر عن الصورة.
- المعاينة تعرض أول الجمل قبل وبعد التعديل.
- الجمل اللي تنتهي قبل 00:00 تُحذف، والباقي يُرقَّم من جديد.
- يكتب ملفات جديدة جانب الأصلية، أو يستبدل الأصلية ويحفظ نسخة .bak.
- يدعم المجلدات الفرعية لموسم كامل، والنص العربي يُنسخ كما هو.
- **الاختبار:** الكود له اختبارات آلية، وجُرّب البرنامج على لينكس بمجلد فيه ملفات إنجليزية وعربية. ملف exe بُني من نفس الكود لكن **لم يُجرَّب على ويندوز** بواسطة المؤلف.

## License

MIT
