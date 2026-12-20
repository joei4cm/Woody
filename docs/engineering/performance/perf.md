# Woody performance

Two labeled versions of the workbench, one machine, one set of passes:
**d5f4fdd** (before — the native workbench as committed) and **bf737bc**
(after — the review fixes and the measurement passes of this round). Every
number in the table below comes from running the same `woody-measure` pass
against a prebuilt binary of each version; no pass compiles anything. The
committed woody-perf.json is the after run's own record; the before run's
numbers are the ones in this table.

## Environment

| | |
| --- | --- |
| Machine | Intel Core Ultra 9 285H, 16 threads, 32 GB RAM |
| OS | Ubuntu 26.04.1, kernel 7.0.0-48-generic |
| Session | GNOME on Wayland; the window runs under XWayland, `DISPLAY=:0` |
| Go | go1.27.4 linux/amd64, `/snap/bin/go`, `GOTOOLCHAIN=local` |
| UI toolkit | mygo v0.11.1, package `ui` |
| GPU | frames present on the GPU (OpenGL). GPU memory is not separately readable here, so it is N/A |

`nproc` reports 3 because the process is capped. The benchmarks run on the
full 16 threads; the window passes run the built binary as a user would
launch it.

## Method

All passes live in `cmd/woody-measure`, which drives a prebuilt binary and
merges what it saw into a woody-perf.json:

    woody-measure startup -bin APP -repo DIR -dir WORK   # cold starts
    woody-measure scroll  -bin APP -repo DIR -dir WORK   # render-side frames
    woody-measure moments -bin APP -repo DIR -dir WORK   # RSS and CPU
    woody-measure clicks  -bin APP -repo DIR -dir WORK   # click to response
    woody-measure merge   -dir WORK                      # assemble the marks

`scroll`, `moments` and `clicks` need the binary built with the automation
plugin (`-tags e2e`, off in the release binary) and `mygo-automation` on
PATH. The repository every pass opens is a copy of `testdata/tiny` with its
own git init and commit.

- **window.interactive.** `WOODY_PERF=1` on the prebuilt binary. The clock
  starts at process start and stops at the in-interface mark: the first
  frame that built the open-repository control, which is when the control
  can take input. The ready-to-show callback also lands a `window.shown`
  mark, the caliber older runs compare with. Three cold starts, median
  taken.
- **repo.open.** The same clock, from the open call to the `repo.opened`
  event, on the one-file repository. Three runs, median taken.
- **Click to response.** The `e2e` binary, driven over the automation
  socket: fill the DM draft, `press --settle` the send, wait for the plan,
  back to the draft, again — five cycles, median taken. d5f4fdd gets one
  cycle, because its redraft guard refuses a second send (see the table's
  note). The number is the press to the frame that shows the plan, and it
  carries the automation socket's own round trip.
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
  upstream issue candidate (see "For upstream").
- **Headless frame benchmark.** `ui.Tester`, the method in mygo's
  `docs/ui/performance.md`: ten frames to warm, then
  `go test ./internal/app -bench Benchmark -benchmem -count=6
  -benchtime=300ms`, medians of six. This counts allocations, which a
  window log does not. The benchmark sources are identical in both trees.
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

## Before and after

| | d5f4fdd (before) | bf737bc (after) |
| --- | --- | --- |
| **Startup and interaction** | | |
| window.interactive, cold start, median (3 runs) | 593 ms — its only mark ended at ready-to-show | 393 ms (382, 393, 397) |
| window.shown, median | = window.interactive | 562 ms (532, 562, 623) |
| repo.open, one-file repository, median | 7 ms (5, 7, 8) | 7 ms (6, 7, 7) |
| Click send → plan frame, median | 84 ms (one cycle, note 2) | 79 ms (72, 74, 79, 85, 94) |
| **Scroll frames** (render side, inside the wheel window) | | |
| Frames / window / rate | 1,000 / 4.27 s / 234 fps | 1,072 / 4.28 s / 251 fps |
| Median / p95 / worst | 1.50 / 3.50 / 5.50 ms | 1.60 / 3.60 / 5.90 ms |
| **Steady frames, headless** (medians of 6) | | |
| Event stream, 4,000 rows | 3.08 ms, 20,174 allocs, 1.70 MB | 3.13 ms, 20,261 allocs, 1.70 MB |
| Review screen | 0.39 ms, 47 allocs | 0.37 ms, 57 allocs |
| Event scroll (wheel event at the bench's frozen clock) | 63.4 ms, 403,475 allocs | 64.4 ms, 405,216 allocs |
| Provider filter | 1.40 ms, 45 allocs | 0.31 ms, 50 allocs |
| **Memory and CPU** (one-second windows) | | |
| Idle on the open repository | 160.7 MiB, 0% | 153.4 MiB, 0% |
| Task running, inside its test step | 181.1 MiB, 1% | 176.8 MiB, 2% |
| Diff on screen | 203.6 MiB, 2% | 180.2 MiB, 1% |

Notes:

1. **window.interactive changed caliber.** bf737bc ends it in the
   interface, at the first frame that built the open-repository control;
   d5f4fdd had no such mark and ended its only one at ready-to-show, which
   is bf737bc's `window.shown`. Same-caliber pair: before's 593 ms against
   after's window.shown 562 ms. The in-interface 393 ms is the contract
   number from here on.
2. **d5f4fdd cannot click twice.** Its redraft guard refuses a second
   draft after 返回修改描述 ("a task is already open"), so its pass ran one
   cycle; bf737bc fixed the guard and runs five. Both numbers carry the
   automation socket's round trip.
3. **repo.open at d5f4fdd double-wrapped the timer**: its Model wrapped the
   mark the Session already made, so its number is the outer wrapper's —
   about a millisecond of bias, visible in the spread.
4. **Provider filter got 4.5× cheaper** because of the duotone icon fix:
   d5f4fdd's colorIcon cloned the SVG (WithDark) on every call, every
   frame; bf737bc caches the two schemes once. The event stream's steady
   frame reproduces d5f4fdd's own published number (3.1 ms, 20,174 allocs)
   within noise.
5. The **event scroll benchmark** wheels at the Tester's frozen clock, so
   it measures one wheel event's own cost — the glide's setup and the rows
   a settled glide rebuilds — not a presented scroll frame. The presented
   frames are the render-side row above. The benchmark code is identical
   in both trees.
6. **Running CPU near idle** is expected here: the scripted agent's task
   waits on its `go test` subprocess, and the subprocess is a different
   process this sample does not count. A busier agent would raise the
   app's own CPU through the events it emits.

## woody-perf.json

The file is the after run's record, in the shape `perf.File` defines:

- `meta` — the binary's label and when the pass ran;
- `marks` — the live session's marks (window.interactive, window.shown,
  repo.open, the task's own), then the scroll pass's `perf.scroll_offset`
  annotations, then one `perf.scroll_frame` per render-side frame in the
  wheel window (`scroll: true`, the log's frame number in `seq`, the
  reconstructed wall clock in `wall_ms`, the frame's own duration in
  `elapsed_ms`);
- `startup`, `scroll_frames`, `clicks` — the pass summaries above;
- `samples` — the three resource samples with their actual windows and the
  GPU's N/A reason.

`perf.scroll_frame` records come only from the render side's log. The
offset annotations never enter `scroll_frames`.

## Native design v2 comparison

The original `woody-perf.json` and the earlier table remain unchanged. The v2 run uses the same prebuilt-binary passes and fixture on this machine; its raw merged record is [`woody-perf-v2.json`](woody-perf-v2.json). One run is useful for detecting large changes, but host scheduling and the renderer's frame-log timestamp reconstruction limit comparisons of individual frames.

| Measure | Before v2 (bf737bc) | Native v2 |
| --- | --- | --- |
| window.interactive, median of 3 | 393 ms | 289 ms (294, 266, 289) |
| window.shown, median of 3 | 562 ms | 446 ms (446, 400, 503) |
| repo.open, median of 3 | 7 ms | 4 ms (3, 4, 6) |
| Scroll frames / window / rate | 1,072 / 4.28 s / 251 fps | 1,056 / 4.26 s / 248 fps |
| Scroll median / p95 / worst | 1.60 / 3.60 / 5.90 ms | 1.70 / 3.80 / 13.90 ms |
| Idle RSS / CPU | 153.4 MiB / 0% | 152.7 MiB / 0% |
| Running RSS / CPU | 176.8 MiB / 2% | 171.7 MiB / 1% |
| Diff RSS / CPU | 180.2 MiB / 1% | 174.4 MiB / 1% |
| Scripted agent first progress | See earlier live marks | 0 ms (rounded to milliseconds) |
| Diff ready → review view built | Not previously instrumented | 6 ms |

The v2 `diff.present` mark begins when the review data is ready and ends when the review view is built; it is not a GPU presentation timestamp. The single worst scroll frame was higher than before; the median and p95 remain close, and this single run cannot establish the cause. GPU memory remains unavailable per process. A separate single-run headless check reported 20,261 allocations for the event-stream fixture, 57 for review, and 34 for Provider filter, against the earlier six-run medians of 20,261, 57 and 50 respectively; these checks cover the fixture screens and do not prove allocation behavior for every possible live state.

## v4 native alignment

The v4 record is [`woody-perf-v4.json`](woody-perf-v4.json). The same harness ran twice for scrolling: 1,001 frames over 4.25 s and 1,067 frames over 4.31 s. Both medians were 1.60 ms; p95 values were 3.20 and 3.50 ms. The worst frames were 14.50 and 25.40 ms. The second sample confirms that the spike changes between runs, so this measurement does not identify a layout regression. Timestamp reconstruction and host scheduling remain limits, and GPU memory is still unavailable per process.

The other single-run results were window.interactive median 256 ms, window.shown median 432 ms, repo.open median 7 ms, click-to-plan median 91 ms, agent.first_progress 0 ms, diff.ready 5 ms, and diff.present 5 ms. Idle, running, and diff RSS were 155.1, 174.0, and 181.1 MiB at 0%, 1%, and 2% CPU. Headless fixture checks remain separate from presented-frame measurements and do not establish allocation behavior for every live state.

## For upstream

Two mygo issue candidates came out of this round:

- **View callbacks do not run on repaint-only frames.** A view that wants
  to observe scrolling — to mark frames, to record offset — only sees the
  frames that rebuild it; a frame that repaints an unchanged view, or that
  scrolls by a list's own following, never reaches it. Counting scroll
  frames from a view callback undercounts, as this round's first attempt
  did. The render side's frame log (MYGO_FRAME_STATS=all) is the complete
  source; an exported per-frame hook, or a scroll event on the context,
  would make in-process observation possible.
- **`ui.List` builds every row when its own height is unbounded.** A list
  placed in a `Scroll`, or given only `Grow` inside a parent whose height
  is not known yet, measures itself as the sum of every row and so builds
  them all. The heights it measured are also discarded when the list's
  width changes, which happens on the first layout. Both are reasonable,
  but a list of a few thousand rows silently costs a full rebuild unless
  the caller knows to give it a fixed height. A note in the list
  documentation, or an estimate the caller can set before the first
  layout, would make the fast path the one people hit first.


## v3 native polish

The native-window run is recorded in [`woody-perf-v3.json`](woody-perf-v3.json); the independent second scroll sample is in [`woody-perf-v3-scroll-repeat.json`](woody-perf-v3-scroll-repeat.json). The two scroll passes recorded 938 and 1,078 frames: median 1.70 and 1.60 ms, p95 3.80 and 3.50 ms, and worst 9.10 ms in both. The repeat reduces reliance on a single sample but does not establish the cause of scheduling variation. The repeat-only merge command reports missing moments data because that directory deliberately contains only scroll data; the complete first run merged successfully. Frame timestamps retain the reconstruction limits described above.

Three cold starts gave medians of 275 ms interactive, 413 ms shown, and 5 ms repository open. Five click-to-plan cycles had a median of 82 ms. Idle, running and diff samples were 152.6, 171.5 and 178.8 MiB RSS, respectively, each at approximately 1% CPU. GPU memory remains unavailable.

Six 300 ms headless runs gave approximately 20,260 allocations per event-stream frame, 67 per review frame, 405,213 per event-scroll benchmark operation and 35 per provider-filter operation. The initial review result exceeded the v2 figure of 57. Reusing the fixed demo line numbers reduced a subsequent single-run check to 57 allocations per review frame; the six-run timing above predates that optimization. These headless figures are fixture results, not a count of presented native frames, and do not establish allocation behavior for every live state.

## v5 shell

The v5 startup record is [`woody-perf-v5.json`](woody-perf-v5.json). Three cold starts on the same harness gave window.interactive median 302 ms (305, 249, 302), window.shown median 478 ms (478, 424, 495), and repo.open median 6 ms (8, 6, 6). v4 was 256, 432, and 7 ms. The interactive increase is about 46 ms on this one sample and stays inside the earlier run-to-run spread; it is not treated as a virtualization regression.

Presented scroll frames and RSS/CPU were not rerun: `mygo-automation` is not installed, and those passes need it. The last measured presented-frame and resource numbers remain the v4 samples. A single 200 ms headless run of the unchanged event fixture built 20,245 allocations per steady frame and 404,903 per scroll benchmark operation, against the v4 six-run figures of about 20,260 and 405,213. Provider filter was 40 allocations. These counts cover the fixture screens only. ui.List and Cache() were not removed.

## Daily work

The MyGo test clock measures UI updates requested by Activity and StepTrack. Each benchmark operation advances one simulated second. On Linux amd64 the foreground stayed at 24 updates/s. The unfocused window fell from 24 to 0 updates/s and from 48 to 0 allocations per simulated second. Reduced motion also produced zero periodic updates. Agent events, network refreshes and approval deadlines remain independent.

```sh
go test ./internal/app/assets -run '^TestWorkActivityClock$' -bench '^BenchmarkWorkActivity$' -benchtime=30x -count=3 -benchmem -v
WOODY_RESOURCE_SAMPLE=1 go test ./internal/app -run '^TestDailyResourceSample$' -count=1 -v
```

One headless 1280 × 800 Linux sample, three seconds per stage, produced the following results. The opt-in sampler advances a test clock at 60 Hz and includes test process overhead. The short CPU samples are noisy. They do not measure GPU presentation, device wakeups or battery life.

| Stage | View builds | CPU, one core | RSS (MiB) |
| --- | ---: | ---: | ---: |
| Nature animation | 71 | 9.66% | 75.84 |
| Resting | 0 | 1.00% | 78.54 |
| Unfocused | 0 | 2.33% | 78.54 |

For a paired Android device with adb, run `python3 deploy/measure_bullseye.py --scenario idle --seconds 300`. Repeat for `stream`, `handoff` and `locked`. The flag labels the sample. Perform the workload manually on the same build, brightness, hosts and network. Compare repeated unplugged runs. The script reads process memory, recent CPU, frame counters and estimated UID power. It does not clear battery history. Missing readings and invalid deltas are null. Android frame counters may omit native surfaces. On iOS repeat the scenarios in Instruments with Energy Log and Animation Hitches. No hardware measurements are included here.
