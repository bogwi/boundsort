package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	resultsDir  = "benchmarks/results"
	benchTime   = "100ms"
	testTimeout = "3m"
)

func main() {
	var (
		benchPattern = flag.String("bench", ".", "Benchmark pattern to run (e.g., 'BenchmarkUtilityVsBudget' or 'BenchmarkUtilityVsBudget/size_100')")
		benchFile    = flag.String("file", "", "Run benchmarks from specific test file (e.g., '00_benchmark_test.go')")
		noCompare    = flag.Bool("no-compare", false, "Skip comparison with previous results")
		customTime   = flag.String("time", benchTime, "Benchmark time duration (e.g., '100ms', '1s')")
	)
	flag.Parse()

	// Get the workspace root (go up from benchmarks/cmd/run to project root)
	workspaceRoot, err := findWorkspaceRoot()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error finding workspace root: %v\n", err)
		os.Exit(1)
	}

	// Change to workspace root for running tests
	if err := os.Chdir(workspaceRoot); err != nil {
		fmt.Fprintf(os.Stderr, "Error changing to workspace root: %v\n", err)
		os.Exit(1)
	}

	// Ensure results directory exists
	resultsPath := filepath.Join(workspaceRoot, resultsDir)
	if err := os.MkdirAll(resultsPath, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating results directory: %v\n", err)
		os.Exit(1)
	}

	// Build benchmark pattern
	testPattern := "^$" // Skip all tests, only run benchmarks

	// Build go test command
	args := []string{
		"test",
		"-run", testPattern,
		"-bench", *benchPattern,
		"-benchmem",
		"-benchtime", *customTime,
		"-timeout", testTimeout,
	}

	// Add file filter if specified
	if *benchFile != "" {
		fmt.Printf("Note: Running benchmarks matching pattern '%s' (use -bench to filter further)\n", *benchPattern)
	}

	// Generate timestamped output filename with run number
	timestamp := time.Now().Format("20060102_150405")

	// Determine next consecutive run number (date-agnostic)
	runNumber := getNextRunNumber(resultsPath)

	var filename string
	if *benchFile != "" {
		// Use file name in the result filename
		baseName := strings.TrimSuffix(*benchFile, "_test.go")
		baseName = strings.TrimSuffix(baseName, ".go")
		filename = fmt.Sprintf("RUN%d_%s_%s.txt", runNumber, timestamp, baseName)
	} else if *benchPattern != "." {
		// Use pattern name (sanitized) in filename
		sanitized := strings.ReplaceAll(*benchPattern, "/", "_")
		sanitized = strings.ReplaceAll(sanitized, "*", "all")
		sanitized = strings.ReplaceAll(sanitized, "^", "")
		sanitized = strings.ReplaceAll(sanitized, "$", "")
		filename = fmt.Sprintf("RUN%d_%s_%s.txt", runNumber, timestamp, sanitized)
	} else {
		filename = fmt.Sprintf("RUN%d_%s_all.txt", runNumber, timestamp)
	}

	outputPath := filepath.Join(resultsPath, filename)

	fmt.Printf("Running benchmarks...\n")
	fmt.Printf("  Pattern: %s\n", *benchPattern)
	if *benchFile != "" {
		fmt.Printf("  File: %s\n", *benchFile)
	}
	fmt.Printf("  Output: %s\n", outputPath)

	// Show the go test command being executed
	cmdStr := "go " + strings.Join(args, " ")
	fmt.Printf("  Command: %s\n", cmdStr)
	fmt.Println()

	// Run benchmarks with progress indicator
	cmd := exec.Command("go", args...)
	outputFile, err := os.Create(outputPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error creating output file: %v\n", err)
		os.Exit(1)
	}
	defer outputFile.Close()

	// Use a pipe to capture stdout and write to file while monitoring
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error creating stdout pipe: %v\n", err)
		os.Exit(1)
	}
	cmd.Stderr = os.Stderr

	// Start the command
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "Error starting benchmarks: %v\n", err)
		os.Exit(1)
	}

	// Start progress monitor
	var wg sync.WaitGroup
	done := make(chan bool)
	wg.Add(1)
	go monitorProgress(outputPath, done, &wg)

	// Copy stdout to file
	_, err = io.Copy(outputFile, stdoutPipe)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error writing output: %v\n", err)
		// Don't exit yet, wait for command to finish
	}

	// Wait for command to complete
	if err := cmd.Wait(); err != nil {
		close(done)
		wg.Wait()
		fmt.Fprintf(os.Stderr, "Error running benchmarks: %v\n", err)
		os.Exit(1)
	}

	// Stop progress monitor
	close(done)
	wg.Wait()

	// Clear the progress line
	fmt.Fprint(os.Stderr, "\r"+strings.Repeat(" ", 80)+"\r\n")

	fmt.Printf("  Benchmarks completed successfully\n")
	fmt.Printf("  Results saved to: %s\n", outputPath)

	// Get file stats
	stat, err := outputFile.Stat()
	if err == nil {
		fmt.Printf("  File size: %d bytes\n", stat.Size())
	}

	// Count lines
	if info, err := os.Stat(outputPath); err == nil && info.Size() > 0 {
		content, _ := os.ReadFile(outputPath)
		lines := strings.Count(string(content), "\n")
		fmt.Printf("  Lines: %d\n", lines)
	}

	fmt.Println()

	// Compare with previous result if requested
	if !*noCompare {
		if err := compareWithPrevious(outputPath, *benchFile, *benchPattern, workspaceRoot); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: Comparison failed: %v\n", err)
			// Don't exit with error, just warn
		}
	}
}

// monitorProgress monitors the benchmark output file and displays progress
func monitorProgress(outputPath string, done chan bool, wg *sync.WaitGroup) {
	defer wg.Done()

	spinner := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	spinnerIdx := 0
	lastBenchmark := ""
	lastSize := int64(0)
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			// Read the output file to find the latest benchmark
			file, err := os.Open(outputPath)
			if err != nil {
				// File might not exist yet or might be locked
				fmt.Fprintf(os.Stderr, "\r%s Running benchmarks...", spinner[spinnerIdx])
				spinnerIdx = (spinnerIdx + 1) % len(spinner)
				continue
			}

			// Check if file has grown (new content)
			stat, err := file.Stat()
			if err != nil {
				file.Close()
				continue
			}

			if stat.Size() > lastSize {
				// File has new content, read from last position
				if _, err := file.Seek(lastSize, 0); err == nil {
					scanner := bufio.NewScanner(file)
					currentBenchmark := lastBenchmark

					for scanner.Scan() {
						line := scanner.Text()
						// Look for benchmark lines: "BenchmarkName    iterations    time ns/op..."
						if strings.HasPrefix(line, "Benchmark") {
							fields := strings.Fields(line)
							if len(fields) > 0 {
								// Extract benchmark name (might have sub-benchmarks like "BenchmarkName/subtest")
								benchName := fields[0]
								// Truncate long names for display
								if len(benchName) > 50 {
									benchName = benchName[:47] + "..."
								}
								currentBenchmark = benchName
							}
						}
					}

					if currentBenchmark != "" {
						lastBenchmark = currentBenchmark
					}
				}
				lastSize = stat.Size()
			}
			file.Close()

			// Display progress
			if lastBenchmark != "" {
				fmt.Fprintf(os.Stderr, "\r%s Running: %s", spinner[spinnerIdx], lastBenchmark)
			} else {
				fmt.Fprintf(os.Stderr, "\r%s Running benchmarks...", spinner[spinnerIdx])
			}
			spinnerIdx = (spinnerIdx + 1) % len(spinner)
		}
	}
}

func findWorkspaceRoot() (string, error) {
	// Start from current directory and go up until we find go.mod
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}

	for {
		goModPath := filepath.Join(dir, "go.mod")
		if _, err := os.Stat(goModPath); err == nil {
			return dir, nil
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			// Reached filesystem root
			return "", fmt.Errorf("go.mod not found")
		}
		dir = parent
	}
}

func compareWithPrevious(currentFile, benchFile, benchPattern, workspaceRoot string) error {
	// Find the most recent previous result file
	previousFile, err := findPreviousResult(currentFile, benchFile, benchPattern, workspaceRoot)
	if err != nil {
		return fmt.Errorf("no previous result found: %v", err)
	}

	fmt.Printf("Comparing with previous result: %s\n", filepath.Base(previousFile))
	fmt.Println()

	// Run format tool to compare
	formatBenchstatPath := filepath.Join(workspaceRoot, "benchmarks", "cmd", "format")

	// Check if format directory exists
	if _, err := os.Stat(formatBenchstatPath); os.IsNotExist(err) {
		return fmt.Errorf("format tool not found at %s", formatBenchstatPath)
	}

	// Build and run the comparison tool
	cmd := exec.Command("go", "run", filepath.Join(formatBenchstatPath, "main.go"), previousFile, currentFile)
	cmd.Dir = workspaceRoot
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		// format tool exits with code 1 if regressions are found
		// This is expected behavior, so we don't treat it as an error
		return nil
	}

	return nil
}

func findPreviousResult(currentFile, benchFile, benchPattern, workspaceRoot string) (string, error) {
	resultsPath := filepath.Join(workspaceRoot, resultsDir)

	// Get all result files
	files, err := filepath.Glob(filepath.Join(resultsPath, "*.txt"))
	if err != nil {
		return "", err
	}

	if len(files) < 2 {
		// Need at least 2 files (current + one previous)
		return "", fmt.Errorf("insufficient result files for comparison")
	}

	// Filter files based on context
	var candidateFiles []string
	currentBase := filepath.Base(currentFile)

	for _, f := range files {
		// Skip the current file
		if filepath.Base(f) == currentBase {
			continue
		}

		// If we're running a specific file, only compare with results from that file
		if benchFile != "" {
			baseName := strings.TrimSuffix(benchFile, "_test.go")
			baseName = strings.TrimSuffix(baseName, ".go")
			if strings.Contains(filepath.Base(f), baseName) {
				candidateFiles = append(candidateFiles, f)
			}
		} else if benchPattern != "." {
			// If we're running a specific pattern, try to match similar files
			sanitized := strings.ReplaceAll(benchPattern, "/", "_")
			sanitized = strings.ReplaceAll(sanitized, "*", "all")
			sanitized = strings.ReplaceAll(sanitized, "^", "")
			sanitized = strings.ReplaceAll(sanitized, "$", "")
			if strings.Contains(filepath.Base(f), sanitized) {
				candidateFiles = append(candidateFiles, f)
			}
		} else {
			// Running all benchmarks - compare with any "all" file
			if strings.Contains(filepath.Base(f), "_all.txt") {
				candidateFiles = append(candidateFiles, f)
			}
		}
	}

	// If no context-specific files found, use all files
	if len(candidateFiles) == 0 {
		candidateFiles = files
		// Remove current file from candidates
		var filtered []string
		for _, f := range candidateFiles {
			if filepath.Base(f) != currentBase {
				filtered = append(filtered, f)
			}
		}
		candidateFiles = filtered
	}

	if len(candidateFiles) == 0 {
		return "", fmt.Errorf("no previous result files found")
	}

	// Sort by modification time (most recent first)
	sort.Slice(candidateFiles, func(i, j int) bool {
		infoI, errI := os.Stat(candidateFiles[i])
		infoJ, errJ := os.Stat(candidateFiles[j])
		if errI != nil || errJ != nil {
			return false
		}
		return infoI.ModTime().After(infoJ.ModTime())
	})

	return candidateFiles[0], nil
}

// getNextRunNumber finds the highest run number across all files (date-agnostic) and returns the next one
func getNextRunNumber(resultsPath string) int {
	// Pattern: RUN<number>_YYYYMMDD_HHMMSS_*.txt
	// Match any RUN number followed by date pattern (8 digits, underscore, 6 digits)
	pattern := regexp.MustCompile(`^RUN(\d+)_\d{8}_\d{6}_`)

	files, err := filepath.Glob(filepath.Join(resultsPath, "*.txt"))
	if err != nil {
		return 1 // Start with RUN1 if we can't read directory
	}

	maxRun := 0
	for _, file := range files {
		baseName := filepath.Base(file)
		matches := pattern.FindStringSubmatch(baseName)
		if len(matches) > 1 {
			if runNum, err := strconv.Atoi(matches[1]); err == nil {
				if runNum > maxRun {
					maxRun = runNum
				}
			}
		}
	}

	return maxRun + 1
}
