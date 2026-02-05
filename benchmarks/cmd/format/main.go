package main

import (
	"bufio"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// isTerminal checks if the file is a terminal
func isTerminal(file *os.File) bool {
	fileInfo, err := file.Stat()
	if err != nil {
		return false
	}
	// Check if it's a character device (terminal)
	return (fileInfo.Mode() & os.ModeCharDevice) != 0
}

// ANSI color codes
const (
	colorReset  = "\033[0m"
	colorRed    = "\033[31m"
	colorYellow = "\033[33m"
	colorOrange = "\033[38;5;208m" // Orange using 256-color mode
)

// Regression thresholds for color coding
const (
	thresholdRed    = 38.0 // >= 38% - red
	thresholdYellow = 16.0 // >= 16% - yellow/orange
)

type BenchmarkData struct {
	Name   string
	TimeNs float64
	Bytes  float64
	Allocs float64
}

type BenchmarkResult struct {
	Name         string
	Baseline     BenchmarkData
	Current      BenchmarkData
	TimeChange   float64
	BytesChange  float64
	AllocsChange float64
	IsRegress    bool
	IsImprove    bool
}

func main() {
	var (
		showImprovements = flag.Bool("show-improvements", false, "Show detailed list of improvements (like regressions)")
		forceColor       = flag.Bool("color", false, "Force color output (default: auto-detect)")
		noColor          = flag.Bool("no-color", false, "Disable color output")
	)
	flag.Parse()

	// Determine if we should use colors
	useColors := false
	if *noColor {
		useColors = false
	} else if *forceColor {
		useColors = true
	} else {
		// Auto-detect: check if stdout is a terminal
		useColors = isTerminal(os.Stdout)
	}

	// Debug output removed - colors should work now

	if flag.NArg() < 2 {
		fmt.Fprintf(os.Stderr, "Usage: %s [flags] <baseline_file> <current_file>\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Flags:\n")
		flag.PrintDefaults()
		os.Exit(1)
	}

	baselineFile := flag.Arg(0)
	currentFile := flag.Arg(1)

	// Extract run numbers from filenames
	baselineRun := extractRunNumber(baselineFile)
	currentRun := extractRunNumber(currentFile)

	baselineData, err := parseBenchmarkFile(baselineFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error parsing baseline: %v\n", err)
		os.Exit(1)
	}

	currentData, err := parseBenchmarkFile(currentFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error parsing current: %v\n", err)
		os.Exit(1)
	}

	results := compareBenchmarks(baselineData, currentData)
	displayResults(results, baselineData, currentData, *showImprovements, useColors, baselineRun, currentRun)
}

func parseBenchmarkFile(filename string) (map[string]BenchmarkData, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	data := make(map[string]BenchmarkData)
	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "Benchmark") {
			continue
		}

		// Parse: BenchmarkName    iterations    time ns/op    bytes B/op    allocs allocs/op
		// Example: BenchmarkUtilityVsBudget/size_100_budget_10-12 	    3086	    400376 ns/op	  107258 B/op	   10656 allocs/op
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}

		name := fields[0]

		// Find ns/op, B/op, allocs/op - they come after the iteration count
		var timeNs, bytes, allocs float64
		for i := 1; i < len(fields); i++ {
			if i+1 < len(fields) && fields[i+1] == "ns/op" {
				timeNs = parseValue(fields[i])
			} else if i+1 < len(fields) && fields[i+1] == "B/op" {
				bytes = parseValue(fields[i])
			} else if i+1 < len(fields) && fields[i+1] == "allocs/op" {
				allocs = parseValue(fields[i])
			}
		}

		if timeNs > 0 {
			data[name] = BenchmarkData{
				Name:   name,
				TimeNs: timeNs,
				Bytes:  bytes,
				Allocs: allocs,
			}
		}
	}

	return data, scanner.Err()
}

func parseValue(s string) float64 {
	// Remove commas and parse
	s = strings.ReplaceAll(s, ",", "")
	val, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return val
}

func compareBenchmarks(baseline, current map[string]BenchmarkData) []BenchmarkResult {
	var results []BenchmarkResult

	// Compare benchmarks that exist in both
	for name, baseData := range baseline {
		currData, exists := current[name]
		if !exists {
			continue
		}

		timeChange := ((currData.TimeNs - baseData.TimeNs) / baseData.TimeNs) * 100
		bytesChange := 0.0
		allocsChange := 0.0

		if baseData.Bytes > 0 {
			bytesChange = ((currData.Bytes - baseData.Bytes) / baseData.Bytes) * 100
		}
		if baseData.Allocs > 0 {
			allocsChange = ((currData.Allocs - baseData.Allocs) / baseData.Allocs) * 100
		}

		// Regression if time/bytes/allocs increased by more than 5%
		isRegress := timeChange > 5.0 || bytesChange > 5.0 || allocsChange > 5.0
		// Improvement if time/bytes/allocs decreased by more than 5%
		isImprove := timeChange < -5.0 || bytesChange < -5.0 || allocsChange < -5.0

		results = append(results, BenchmarkResult{
			Name:         name,
			Baseline:     baseData,
			Current:      currData,
			TimeChange:   timeChange,
			BytesChange:  bytesChange,
			AllocsChange: allocsChange,
			IsRegress:    isRegress,
			IsImprove:    isImprove,
		})
	}

	return results
}

func displayResults(results []BenchmarkResult, baseline, current map[string]BenchmarkData, showImprovements bool, useColors bool, baselineRun, currentRun string) {
	// Find missing benchmarks
	var missingInCurrent []string
	var missingInBaseline []string

	for name := range baseline {
		if _, exists := current[name]; !exists {
			missingInCurrent = append(missingInCurrent, name)
		}
	}

	for name := range current {
		if _, exists := baseline[name]; !exists {
			missingInBaseline = append(missingInBaseline, name)
		}
	}

	// Separate regressions from improvements
	var regressions []BenchmarkResult
	var improvements []BenchmarkResult
	var unchanged []BenchmarkResult

	for _, r := range results {
		if r.IsRegress {
			regressions = append(regressions, r)
		} else if r.IsImprove {
			improvements = append(improvements, r)
		} else {
			unchanged = append(unchanged, r)
		}
	}

	fmt.Println("=" + strings.Repeat("=", 78))
	fmt.Println("BENCHMARK REGRESSION ANALYSIS")
	fmt.Println("=" + strings.Repeat("=", 78))
	fmt.Println()

	// Show missing benchmarks warning
	if len(missingInCurrent) > 0 || len(missingInBaseline) > 0 {
		fmt.Println("WARNING: Benchmark sets differ!")
		fmt.Println(strings.Repeat("-", 80))
		if len(missingInCurrent) > 0 {
			fmt.Printf("Missing in current (%d):\n", len(missingInCurrent))
			for _, name := range missingInCurrent[:min(10, len(missingInCurrent))] {
				fmt.Printf("  - %s\n", name)
			}
			if len(missingInCurrent) > 10 {
				fmt.Printf("  ... and %d more\n", len(missingInCurrent)-10)
			}
		}
		if len(missingInBaseline) > 0 {
			fmt.Printf("Missing in baseline (%d):\n", len(missingInBaseline))
			for _, name := range missingInBaseline[:min(10, len(missingInBaseline))] {
				fmt.Printf("  - %s\n", name)
			}
			if len(missingInBaseline) > 10 {
				fmt.Printf("  ... and %d more\n", len(missingInBaseline)-10)
			}
		}
		fmt.Println()
	}

	if len(regressions) > 0 {
		fmt.Printf("REGRESSIONS (%s is WORSE than %s):\n", currentRun, baselineRun)
		fmt.Println(strings.Repeat("-", 80))
		for _, r := range regressions {
			fmt.Printf("  %s\n", r.Name)
			if r.TimeChange > 5.0 {
				color := colorForRegression(r.TimeChange, useColors)
				reset := ""
				if color != "" {
					reset = colorReset
				}
				fmt.Printf("    Time:    %s%.1f%%%s slower (%.0f ns -> %.0f ns)\n",
					color, r.TimeChange, reset,
					r.Baseline.TimeNs, r.Current.TimeNs)
			}
			if r.BytesChange > 5.0 {
				color := colorForRegression(r.BytesChange, useColors)
				reset := ""
				if color != "" {
					reset = colorReset
				}
				fmt.Printf("    Memory:  %s%.1f%%%s more (%.0f B -> %.0f B)\n",
					color, r.BytesChange, reset,
					r.Baseline.Bytes, r.Current.Bytes)
			}
			if r.AllocsChange > 5.0 {
				color := colorForRegression(r.AllocsChange, useColors)
				reset := ""
				if color != "" {
					reset = colorReset
				}
				fmt.Printf("    Allocs:  %s%.1f%%%s more (%.0f -> %.0f)\n",
					color, r.AllocsChange, reset,
					r.Baseline.Allocs, r.Current.Allocs)
			}
			fmt.Println()
		}
	}

	if len(improvements) > 0 {
		if showImprovements {
			fmt.Printf("IMPROVEMENTS (%s is BETTER than %s):\n", currentRun, baselineRun)
			fmt.Println(strings.Repeat("-", 80))
			for _, r := range improvements {
				fmt.Printf("  %s\n", r.Name)
				if r.TimeChange < -5.0 {
					fmt.Printf("    Time:    %.1f%% faster (%.0f ns -> %.0f ns)\n",
						r.TimeChange, r.Baseline.TimeNs, r.Current.TimeNs)
				}
				if r.BytesChange < -5.0 {
					fmt.Printf("    Memory:  %.1f%% less (%.0f B -> %.0f B)\n",
						r.BytesChange, r.Baseline.Bytes, r.Current.Bytes)
				}
				if r.AllocsChange < -5.0 {
					fmt.Printf("    Allocs:  %.1f%% fewer (%.0f -> %.0f)\n",
						r.AllocsChange, r.Baseline.Allocs, r.Current.Allocs)
				}
				fmt.Println()
			}
		} else {
			fmt.Printf("IMPROVEMENTS (%s is BETTER than %s): %d benchmarks\n", currentRun, baselineRun, len(improvements))
			fmt.Println("  (Use -show-improvements flag to see details)")
			fmt.Println()
		}
	}

	if len(unchanged) > 0 {
		fmt.Printf("UNCHANGED (No significant difference): %d benchmarks\n", len(unchanged))
		fmt.Println()
	}

	// Calculate statistics
	regressStats := calculateStats(regressions, true)
	improveStats := calculateStats(improvements, false)

	// Summary
	fmt.Println("SUMMARY:")
	fmt.Println(strings.Repeat("-", 80))
	fmt.Printf("Total compared:       %d\n", len(results))
	fmt.Printf("Regressions:          %d\n", len(regressions))
	if len(regressions) > 0 && regressStats.count > 0 {
		fmt.Printf("  Max regression:     %.1f%%\n", regressStats.max)
		fmt.Printf("  Min regression:     %.1f%%\n", regressStats.min)
		fmt.Printf("  Avg regression:     %.1f%%\n", regressStats.avg)
	}
	fmt.Printf("Improvements:         %d\n", len(improvements))
	if len(improvements) > 0 && improveStats.count > 0 {
		// For improvements, values are negative, so:
		// - min (most negative) = best improvement (largest %)
		// - max (least negative) = smallest improvement (smallest %)
		fmt.Printf("  Max improvement:    %.1f%%\n", math.Abs(improveStats.min)) // min is most negative (best improvement)
		fmt.Printf("  Min improvement:    %.1f%%\n", math.Abs(improveStats.max)) // max is least negative (smallest improvement)
		fmt.Printf("  Avg improvement:    %.1f%%\n", math.Abs(improveStats.avg))
	}
	fmt.Printf("Unchanged:            %d\n", len(unchanged))
	fmt.Printf("Missing in current:   %d\n", len(missingInCurrent))
	fmt.Printf("Missing in baseline:  %d\n", len(missingInBaseline))

	fmt.Println()
	fmt.Println("NOTE:")
	fmt.Println("  Boundsort is benchmarked with Go's native benchmark tool.")
	fmt.Println("  Benchmark results fluctuate widely. Regressions should generally ")
	fmt.Println("  not be considered serious unless the specific")
	fmt.Println("  benchmark is directly related to recent code changes or")
	fmt.Println("  you constantly seeing regressions against the same RUN number.")
	fmt.Println("  ---")
	fmt.Println("  Check benchmarks/README.md for more on how to run benchmarks.")

	if (regressStats.max > 62.0) || (regressStats.avg > 25.0) {
		fmt.Println()
		fmt.Println("WARNING: High regressions detected! Review the benchmarks above.")
		os.Exit(1)
	} else if len(regressions) > 0 {
		fmt.Println()
		fmt.Println("WARNING: Some regressions are detected. Might be benign.")
		os.Exit(0) // Not an error, just a warning
	} else {
		fmt.Println()
		fmt.Println("No regressions detected. All good!")
		os.Exit(0) // Success
	}
}

// colorForRegression returns the appropriate ANSI color code based on regression percentage
// Returns empty string if no color should be applied or colors are disabled
// Uses rounded value to match what's displayed (%.1f rounds to 1 decimal place)
func colorForRegression(percent float64, useColors bool) string {
	if !useColors {
		return ""
	}
	// Round to 1 decimal place to match display format, then check thresholds
	rounded := math.Round(percent*10) / 10
	if rounded >= thresholdRed {
		return colorRed
	} else if rounded >= thresholdYellow {
		return colorYellow
	}
	return "" // No color for values below threshold
}

type stats struct {
	max   float64
	min   float64
	avg   float64
	count int
}

// calculateStats calculates max, min, and average from regression/improvement percentages
func calculateStats(results []BenchmarkResult, isRegression bool) stats {
	if len(results) == 0 {
		return stats{}
	}

	var values []float64
	for _, r := range results {
		// Collect all significant changes
		if isRegression {
			// For regressions: collect positive changes > 5%
			if r.TimeChange > 5.0 {
				values = append(values, r.TimeChange)
			}
			if r.BytesChange > 5.0 {
				values = append(values, r.BytesChange)
			}
			if r.AllocsChange > 5.0 {
				values = append(values, r.AllocsChange)
			}
		} else {
			// For improvements: collect negative changes < -5%
			if r.TimeChange < -5.0 {
				values = append(values, r.TimeChange)
			}
			if r.BytesChange < -5.0 {
				values = append(values, r.BytesChange)
			}
			if r.AllocsChange < -5.0 {
				values = append(values, r.AllocsChange)
			}
		}
	}

	if len(values) == 0 {
		return stats{}
	}

	max := values[0]
	min := values[0]
	sum := 0.0

	for _, v := range values {
		if v > max {
			max = v
		}
		if v < min {
			min = v
		}
		sum += v
	}

	return stats{
		max:   max,
		min:   min,
		avg:   sum / float64(len(values)),
		count: len(values),
	}
}

// extractRunNumber extracts the run number from a filename
// Returns "RUNN" format if found, or "Baseline"/"Current" as fallback
func extractRunNumber(filename string) string {
	baseName := filepath.Base(filename)
	// Pattern: RUN<number>_YYYYMMDD_HHMMSS_*.txt
	pattern := regexp.MustCompile(`^RUN(\d+)_`)
	matches := pattern.FindStringSubmatch(baseName)
	if len(matches) > 1 {
		return fmt.Sprintf("RUN%s", matches[1])
	}
	// Fallback: try to extract from old format or use generic name
	// If it's the baseline file (first arg), use "Baseline", otherwise "Current"
	// But we can't determine that here, so use a generic approach
	if strings.Contains(baseName, "baseline") || strings.HasPrefix(baseName, "baseline") {
		return "Baseline"
	}
	return "Current"
}
