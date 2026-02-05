# Boundsort Benchmark Suite

A Go-based benchmark suite for the boundsort framework that automatically runs benchmarks, saves timestamped results, and compares with previous runs.

## Features

- Pure Go implementation (no shell scripts)
- Automatic timestamped result files in `benchmarks/results/`
- Automatic comparison with previous results
- Support for running all benchmarks or specific patterns
- Context-aware comparison (compares similar benchmark sets)

## Usage

### Run All Benchmarks

```bash
go run ./benchmarks/cmd/run
```

This will:
1. Run all benchmarks
2. Save results to `benchmarks/results/RUNN_YYYYMMDD_HHMMSS_all.txt` (where N is the run number for the day)
3. Automatically compare with the most recent previous "all" benchmark result

### Run Specific Benchmark Pattern

```bash
# Run a specific benchmark function
go run ./benchmarks/cmd/run -bench BenchmarkUtilityVsBudget

# Run a specific sub-benchmark
go run ./benchmarks/cmd/run -bench "BenchmarkUtilityVsBudget/size_100"
```

### Run Benchmarks from a Specific File

```bash
# Note: Go test doesn't support file filtering directly.
# Use -bench pattern to match benchmarks in that file, e.g.:
go run ./benchmarks/cmd/run -bench BenchmarkBoundedQuickSort -file 02_engine_boundedquicksort_benchmark_test.go
```

The `-file` flag is used for naming the output file and comparison context, but you still need to use `-bench` to filter which benchmarks to run.

### Skip Comparison

```bash
go run ./benchmarks/cmd/run -no-compare
```

### Custom Benchmark Duration

```bash
go run ./benchmarks/cmd/run -time 1s
```

## Command Line Options

- `-bench <pattern>`: Benchmark pattern to run (default: `.` for all)
- `-file <filename>`: Test file name (for output naming and comparison context)
- `-no-compare`: Skip comparison with previous results
- `-time <duration>`: Benchmark time duration (default: `100ms`)

## Result Files

All benchmark results are saved in `benchmarks/results/` with the following naming convention:

- `RUNN_YYYYMMDD_HHMMSS_all.txt` - All benchmarks (N is the run number for the day, starting at 1)
- `RUNN_YYYYMMDD_HHMMSS_<pattern>.txt` - Specific benchmark pattern
- `RUNN_YYYYMMDD_HHMMSS_<filename>.txt` - Benchmarks from specific file

The run number (N) increments automatically for each run on the same day, allowing you to track multiple benchmark runs. For example:
- `RUN1_20260102_120000_all.txt` - First run on Jan 2, 2026 at noon
- `RUN2_20260102_140000_all.txt` - Second run on Jan 2, 2026 at 2pm

## Comparison Logic

The suite automatically finds the most recent previous result file that matches the current run context:

- If running all benchmarks: compares with the most recent `*_all.txt` file
- If running a specific pattern: compares with files containing that pattern
- If running from a specific file: compares with files from that same test file

The comparison uses `benchmarks/cmd/format` to detect regressions (>5% increase in time, memory, or allocations).

### Manual Comparison

You can also manually compare two benchmark result files:

```bash
# Basic comparison (shows regressions automatically, improvements as summary)
go run ./benchmarks/cmd/format benchmarks/results/file1.txt benchmarks/results/file2.txt

# Show detailed improvements list
go run ./benchmarks/cmd/format -show-improvements benchmarks/results/file1.txt benchmarks/results/file2.txt
```

## Examples

```bash
# Run all benchmarks and compare
go run ./benchmarks/cmd/run

# Run only utility benchmarks
go run ./benchmarks/cmd/run -bench BenchmarkUtilityVsBudget

# Run quick sort benchmarks with longer duration
go run ./benchmarks/cmd/run -bench BenchmarkBoundedQuickSort -time 500ms

# Run and skip comparison (faster for quick checks)
go run ./benchmarks/cmd/run -bench BenchmarkComparison -no-compare
```

## Integration with CI/CD

The benchmark suite exits with code 1 if regressions above a certain threshold are detected (via `benchmarks/cmd/format`), making it suitable for CI/CD pipelines:

```bash
go run ./benchmarks/cmd/run || exit 1
```

## Tools

### Benchmark Runner (`benchmarks/cmd/run`)

Main tool for running benchmarks and automatic comparison.

### Benchmark Formatter (`benchmarks/cmd/format`)

Tool for comparing benchmark results. Automatically shows regressions in detail. Use `-show-improvements` flag to see detailed improvement listings.

**Flags:**
- `-show-improvements`: Show detailed list of improvements (like regressions are automatically shown)

