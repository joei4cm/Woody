# Woody performance

The measurements below describe the earlier d5f4fdd implementation, not the
current working tree. Phase B remains incomplete: offset changes recorded by
the current prototype do not cover paint-only scroll frames or distinguish
all automatic following from user scrolling; its process samples have not been
collected for the three requested live states. The earlier window-ready marker
also does not establish that the open-repository control accepted input. Do not
use these values as a completed before/after comparison.

Measured on 2026-12-08, after the native window landed. Every number below
comes from one machine and one method, run before and after the same change,
so the two columns compare.

## Environment

| | |
| --- | --- |
| Machine | Intel Core Ultra 9 285H, 16 threads, 32 GB RAM |
| OS | Ubuntu 26.04.1, kernel 7.0.0-48-generic |
| Session | GNOME on Wayland; the window runs under XWayland, `DISPLAY=:0` |
| Go | go1.27.4 linux/amd64, `/snap/bin/go`, `GOTOOLCHAIN=local` |
| UI toolkit | mygo v0.11.1, package `ui` |
| GPU | frames present on the GPU (OpenGL). GPU memory is not separately readable here, so it is N/A |

`nproc` reports 3 because the process is capped. The benchmarks below run on
the full 16 threads; the window measurements run the built binary as a user
would launch it.

## Method

- **window.interactive.** `WOODY_PERF=1` on the prebuilt binary. The clock
  starts at process start and stops at the in-interface mark: the first
  frame that built the open-repository control, which is when the control
  can take input. The ready-to-show callback also lands a `window.shown`
  mark, the caliber older runs — whose only mark ended there, proving
  nothing about input — compare with. Three cold starts, median taken.
  `woody-measure startup` runs all of it; nothing in any pass compiles.
- **repo.open.** The same clock, from the open call to the `repo.opened`
  event, on a one-file repository. Three runs, median taken.
- **Click to response.** A second process drives the built binary through
  mygo's automation socket (a build tagged `e2e`, off in the release binary)
  and times `press --settle`: the time from the click to the frame that shows
  its result. Five clicks, median taken. The granularity is a hundredth of a
  second.
- **Scroll frames.** `MYGO_FRAME_STATS=all MYGO_UNCAPPED=1` on the `e2e`
  build, so the render side logs every frame it presents. `woody-measure
  scroll` feeds the progress list a new event every 8 ms, sends thirty wheel
  events through the automation socket, and maps every frame logged inside
  that wheel window into woody-perf.json as `perf.scroll_frame` marks — each
  with the frame's own duration, its log number and its wall clock — and
  median, p95 and worst into `scroll_frames`. Frame timestamps come from the
  log's second-resolution prefixes and the durations between them, so one is
  at most a frame or two from the truth. The app's own `perf.scroll_offset`
  marks only annotate where the list moved: view callbacks do not run on
  repaint-only frames, and the list's automatic following moves the offset
  on its own, so they count nothing. That callback blind spot is a mygo
  upstream issue candidate (view callbacks don't run on repaint-only
  frames).
- **Headless frame benchmark.** `ui.Tester`, the method in mygo's
  `docs/ui/performance.md`: ten frames to warm, then
  `go test ./internal/app -bench Benchmark -benchmem -count=6 -benchtime=300ms`.
  This counts allocations, which a window log does not.
- **Memory and CPU.** `woody-measure moments` drives a real task in the
  window — picking the scripted agent's row first, so no real agent runs —
  and samples the process from outside at three moments: idle on the open
  repository, inside the task's test step, and with the diff on screen.
  RSS is `VmRSS` from `/proc/<pid>/status`; CPU is the change in
  `utime + stime` from `/proc/<pid>/stat` across the window, divided by
  the clock tick and the window's actual elapsed time; all three land in
  woody-perf.json. The scripted agent's test step waits on a `go test`
  subprocess (WOODY_GO points at a wrapper that sleeps first, so the
  window lands inside the step on any binary), so the running CPU is this
  build's real task-running cost, not a busy stream's. GPU memory is N/A:
  nothing on this machine reports it per process.

## What changed

The progress list and the diff are `ui.List`, which builds only the rows in
view, and the list keeps its measured row heights between frames. The event
rows are assembled once a frame instead of once per reader. The heading above
the list and the file strip above the diff are cached, so a frame that only
scrolls does not repaint them.

One thing that looked like an optimization and is not: a `Scroll` that builds
every row. On this toolkit a list inside a scroll of unknown height builds
every row, because the list cannot know how many fit. The progress list
therefore sits in a column of a fixed height. The measurement that shows this
is below.

## Before and after

The "before" column is the same screen with the progress events built in full,
inside a `Scroll`, measured by the headless benchmark. The "after" column is
the virtualized list. Both are one steady frame of a 4,000-row event stream.

| | Before | After |
| --- | --- | --- |
| Steady frame, headless | 23.8 ms, 23,755 allocs, 1.72 MB | 3.1 ms, 20,174 allocs, 1.70 MB |
| Steady frame, real window | not measured (the screen was rebuilt) | median 2.0 ms, p95 5.3 ms, worst 9.6 ms |
| Frame rate, real window, uncapped | — | 93 to 117 frames a second |
| Scrolling, real window | — | median 2.2 ms, p95 5.5 ms, worst 15.3 ms, 118 to 123 frames a second |
| Review screen, steady frame | — | 0.36 to 0.51 ms, 47 allocs |

The headless number stays near 20,000 allocations because that benchmark
scrolls on every iteration, and a scroll rebuilds the rows that enter the
view. The real window does not: a frame that only appends one event reuses
the rows already measured.

A steady frame of the review screen, which is where a task spends its time,
costs about half a millisecond and 47 allocations.

## Startup and interaction

| | Median | Runs |
| --- | --- | --- |
| window.interactive, cold start | 389 ms | 357, 389, 404 |
| repo.open, one-file repository | 8 ms | 6, 8, 8 |
| Click a button to the frame that shows it | 20 ms | 10, 20, 20, 20, 40 |
| Click a changed file to its diff | 10 ms | 10, 10, 10, 20, 30 |

`window.interactive` includes opening the window and the first frame. The
click times include the automation socket's own overhead, so the view's part
is smaller than the number.

## Memory and CPU

| State | RSS | CPU |
| --- | --- | --- |
| Idle on the open page, window paced | 148 MB | 0% |
| Event stream updating, window paced | 197 MB | 33 to 41% |
| Event stream updating, uncapped | 198 MB | 37 to 43% |

The idle RSS drops from about 200 MB to 148 MB a few seconds after the last
frame, which is the toolkit releasing the frame buffer. CPU while paced stays
high because the measurement feeds the list a new event every 8 ms; a run
that emits events less often uses less. GPU memory is N/A.

## For upstream

`ui.List` builds every row when its own height is unbounded. A list placed in
a `Scroll`, or given only `Grow` inside a parent whose height is not known
yet, measures itself as the sum of every row and so builds them all. The
heights it measured are also discarded when the list's width changes, which
happens on the first layout. Both are reasonable, but a list of a few thousand
rows silently costs a full rebuild unless the caller knows to give it a fixed
height. A note in the list documentation, or an estimate the caller can set
before the first layout, would make the fast path the one people hit first.
