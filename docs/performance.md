# Matrix performance

These are local measurements against Matrix revision `6d9528d`. The tests exercise an in-memory terminal, including reconciliation, layout, paint and output encoding where those stages run. A physical terminal adds transport and display costs.

## Application benchmarks

| Workload | Original | Rewrite | Bytes allocated, original → rewrite | Allocations, original → rewrite |
| --- | ---: | ---: | ---: | ---: |
| Dashboard, half blocks | 4.54 µs | 4.37 µs | 1,568 → 1,568 | 4 → 4 |
| Dashboard, Kitty | 124.12 µs | 4.45 µs | 1,568 → 1,568 | 4 → 4 |
| Dashboard, Sixel | 123.04 µs | 4.51 µs | 1,648 → 1,568 | 5 → 4 |
| 50,000 rows, one Down key | 297.59 µs | 124.64 µs | 392,327 → 24,677 | 1,187 → 134 |
| 100 spinners, 80 ms step | 196.50 µs | 166.24 µs | 176,704 → 163,183 | 1,100 → 793 |
| Paste 1 character and clear | 36.11 µs | 27.77 µs | 35,328 → 20,176 | 213 → 128 |
| Paste 1,000 characters and clear | 1.56 ms | 48.07 µs | 160,934 → 53,536 | 281 → 232 |
| Paste 10,000 characters and clear | 128.73 ms | 88.38 µs | 2,211,284 → 200,993 | 304 → 232 |
| Resize and reflow | 255.69 µs | 248.65 µs | 66,707 → 66,449 | 432 → 425 |
| Idle flush | 114.3 ns | 118.2 ns | 0 → 0 | 0 → 0 |
| Typing with 100 spinners | 226.01 µs | 191.48 µs | 185,853 → 172,095 | 1,174 → 863 |

The largest gains came from keeping native graphics in place during neighboring text updates and avoiding repeated scans of pasted text. Idle flushes emitted zero bytes and allocated no memory in both versions.

### Input latency with 100 spinners

| Metric | Original | Rewrite |
| --- | ---: | ---: |
| p95 | 379.06 µs | 341.69 µs |
| p99 | 506.71 µs | 457.10 µs |
| Mean terminal bytes per operation | 454.5 | 454.4 |

## One cell in two encoders

Both tests alternate A and B at column 60, row 18 of a warmed 120×36 buffer and write the result to a reusable byte buffer. Synchronized output is off. The test varies whether scroll-region optimization is enabled. The cell itself stays in place.

| Encoder | Scroll optimization | Time | Allocated | Terminal bytes |
| --- | --- | ---: | ---: | ---: |
| Matrix | On | 1.18 µs | 0 B | 13 |
| Matrix | Off | 1.14 µs | 0 B | 13 |
| Ultraviolet | On | 86.54 µs | 7,520 B | 4 |
| Ultraviolet | Off | 61.34 µs | 4,448 B | 4 |

Matrix completed this narrow workload faster. Ultraviolet emitted fewer bytes. The comparison uses Matrix's internal diff encoder and Ultraviolet's public `RenderBuffer` and `TerminalRenderer`. The APIs perform different bookkeeping. This test cannot rank whole frameworks, terminal emulators, large repaints or real application latency.

## What the tests measure

- **Dashboard** changes the foreground of one fixed-size cell next to a static 80×12 pixel panel on a 120×36 screen. The new renderer paints one cell, visits zero layout nodes and sends 58 bytes. The initial image upload is outside the timed loop. [Isolation tests](../tests/rendering_test.go) also check that an unrelated change does not retransmit an image.
- **Virtual list** moves down one item at a time on a 120×36 screen with 50,000 prebuilt strings, starting after two pages. The default renderer reuses visible labels. Custom renderers still run for visible rows.
- **Animation** advances a virtual clock by 80 ms for 100 spinners. **Typing** alternates a key and Backspace with an animation step due in the same flush. The latency samples cover synchronous dispatch through in-memory output. They exclude clock advancement, OS input delivery and terminal display time. The benchmark records up to the last 8,192 samples in each run.
- **Paste** inserts ASCII text into an empty input, clears the parent value and flushes. A one-character paste exercises the paste handler. Regular typing uses the key handler.
- **Resize** alternates an 80×24 and a 120×36 card containing wrapped text. **Idle** calls FlushSync with no pending updates and asserts no terminal output.

Input callbacks on Linux and Windows briefly pin their goroutine to identify urgent updates without walking the stack on each setter. Other platforms and transitions use a goroutine lookup based on Go's stack header. Keep synchronous callbacks short. Schedule blocking work outside the input handler.

## Reproduce

Run the Matrix benchmarks in the repository root. The optional comparison lives in [its own module](../benchmarks/ultraviolet) to keep benchmark dependencies out of application builds.

```sh
export GOMAXPROCS=2
go test -p=1 -run '^$' -bench . -benchmem -benchtime=500ms -count=3 ./...
cd benchmarks/ultraviolet
go test -run '^$' -bench . -benchmem -benchtime=500ms -count=3
```

These measurements used a Core i9-12900K, Linux amd64 and Go 1.27.5 with two logical CPUs selected by `taskset -c 4,6`. Each round ran the baseline, the rewrite and Ultraviolet in that order with `-count=1`. Entries are the median of three rounds per metric. The machine was shared. Treat small differences as noise. Very slow baseline pastes yielded only a few iterations per round.

To reproduce the baseline, extract revision `6d9528d` into a separate directory. Copy [the application benchmarks](../tests/benchmark_test.go), [the cell benchmark](../diff_benchmark_test.go) and the test terminal's `OutputLen` method into it. Add the `graphicsCaps` helper from [rendering_test.go](../tests/rendering_test.go) to the benchmark file and omit the line reporting `stats.CellsPainted`, which the old runtime didn't expose. In the baseline input benchmark, pass `Value: value` in place of `Value: &value` to match the older input API. Keep the fixtures the same for both builds.
