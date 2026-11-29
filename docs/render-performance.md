# Navigation and karaoke render benchmarks

Measured on 2026-11-28 with Go 1.27.4 on Linux amd64, using an AMD Ryzen 7 3700U. Each result is the median of three 6,000-operation runs. Time and memory cover one Bubble Tea update and its resulting view.

| Workload | Terminal | Time per operation | Time budget | Bytes per operation | Allocations per operation | Allocation budget |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| Navigate with `j` / `k` | 120 × 40 | 20.86 µs | 150 µs | 9,142 | 6 | 40 |
| Navigate with `j` / `k` | 200 × 60 | 31.32 µs | 300 µs | 20,068 | 9 | 60 |
| Karaoke frame | 120 × 40 | 12.01 µs | 50 µs | 2,030 | 5 | 6 |
| Karaoke frame | 200 × 60 | 15.81 µs | 80 µs | 4,162 | 6 | — |

The plan also caps navigation at 120 KB per operation at 120 × 40. It specifies a time budget alone for karaoke at 200 × 60. All four workloads met their respective limits on this machine.

Navigation alternates 64 downward and 64 upward keypresses over an 80-track playlist. Karaoke advances a simulated clock by 200 ms per frame for 600 frames per cycle, with a lyric change every four seconds. The regression verifies the highlighted lyric after two simulated minutes and checks average allocation counts in the normal test suite. Each workload renders the application in memory. Terminal I/O and backend latency are outside these measurements. [Benchmark and regression test](../internal/tui/app/render_bench_test.go)

To reproduce the measurements from the repository root, run

```sh
go test ./internal/tui/app -run '^$' -bench '^Benchmark(KeyNavigation|KaraokeFrame)$' -benchmem -benchtime=6000x -count=3
```
