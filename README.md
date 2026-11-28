# Attendance Check

Desktop app (Wails + Svelte + SQLite) that checks the monthly Infotech attendance export against the Schedule Record.

## Develop

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@latest
wails dev          # opens the app; also usable from a browser at http://localhost:34115
go test ./...      # day-evaluation rules + storage
```

Set `ATTENDANCE_DB=/path/to/test.db` to use a throwaway database while developing.

## Build for Windows (from macOS)

```bash
wails build -platform windows/amd64   # -> build/bin/attendance-check.exe
```

The pure-Go SQLite driver needs no C compiler, so cross-compiling works. Windows 10/11 already ships WebView2.

Data lives in `%APPDATA%\AttendanceCheck\attendance.db` (macOS: `~/Library/Application Support/AttendanceCheck/`).

## Releasing

CI (`.github/workflows/ci.yml`) runs the tests and a full Windows build on every pull request and push to `main`.

To ship a version, tag a commit on `main` that passed CI:

```bash
git tag v1.2.0
git push origin v1.2.0
```

The Release workflow builds `attendance-check-v1.2.0-windows.exe` with the version stamped in (shown in Settings and the
window title) and publishes it on the repo's Releases page with notes generated from the merged changes.
Use `vMAJOR.MINOR.PATCH`: bump PATCH for fixes, MINOR for new features, MAJOR for changes she can't upgrade from.

## Projects

A project is one month's check: an **Infotech export** plus a **Schedule Record**, added together in the New project dialog (☰ menu → New project).
Each box validates its file (right kind, readable, month) and both are checked against each other (same month, names match).
Either file can be replaced later under **⚙ Settings**; memos and resolved names belong to the project and are kept.
Several projects may cover the same month.

People are matched by name: word order, case, accents, a dropped middle name, a shortened word or a one-letter typo are tolerated
(`match.go`). Anyone found in only one file is flagged in the chart.

## Rules (see `attendance.go`, `chart.go`)

- One Infotech row = one punch. Punches under 2 minutes after the previous one are dropped as double taps.
- 4 punches → worked = (lunch out − in) + (out − lunch in), rounded down to whole hours.
- On half days (scheduled ≤ 4 h), a plain in/out with no lunch is complete.
- Any other count → `err` (red); missing slots count as zero.
- Expected hours come from the schedule cell: a number is the hours, `RES` is a rest day, anything else (`O`, `SICK`, `PH`, …) is a day off.
- Only shortfalls are red. People who aren't in the schedule show their punches but aren't judged on hours.

Not yet: manual name matching when the automatic one fails.
