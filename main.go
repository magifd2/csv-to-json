package main

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
)

// version is set by the build process
var version = "dev"

func main() {
	// Define and parse the version flag
	showVersion := flag.Bool("v", false, "print version information")
	flag.BoolVar(showVersion, "version", false, "print version information")
	flag.Parse()

	if *showVersion {
		fmt.Printf("csv-to-json version %s\n", version)
		os.Exit(0)
	}

	// Determine input source: file or stdin
	var reader io.Reader
	if len(flag.Args()) > 0 {
		filePath := flag.Arg(0)
		file, err := os.Open(filePath)
		if err != nil {
			log.Fatalf("Error opening file: %v", err)
		}
		defer func() { _ = file.Close() }()
		reader = file
	} else {
		// Check if there is data on stdin
		stat, _ := os.Stdin.Stat()
		if (stat.Mode() & os.ModeCharDevice) != 0 {
			fmt.Println("Usage: csv-to-json [flags] <input_file_path>")
			fmt.Println("Or pipe data from stdin: cat data.csv | csv-to-json")
			os.Exit(1)
		}
		reader = os.Stdin
	}

	// Run the conversion
	if err := convert(reader, os.Stdout); err != nil {
		log.Fatalf("Error during conversion: %v", err)
	}
}

// checkHeader refuses a name used twice: an object has one value for it, so the
// other column would be dropped without a word.
func checkHeader(header []string) error {
	first := make(map[string]int, len(header))
	for i, name := range header {
		if name == "" {
			continue // judged by the values, in convert
		}
		if j, taken := first[name]; taken {
			return fmt.Errorf("columns %d and %d are both named %q; rename one to keep both", j+1, i+1, name)
		}
		first[name] = i
	}
	return nil
}

func convert(in io.Reader, out io.Writer) error {
	// Excel starts a UTF-8 CSV with a byte order mark. It is not part of the
	// first column's name.
	buffered := bufio.NewReader(in)
	if mark, _ := buffered.Peek(3); bytes.Equal(mark, []byte("\xef\xbb\xbf")) {
		_, _ = buffered.Discard(3)
	}
	csvReader := csv.NewReader(buffered)

	// Read the header row
	header, err := csvReader.Read()
	if err == io.EOF {
		return fmt.Errorf("empty CSV input")
	}
	if err != nil {
		return fmt.Errorf("failed to read header: %w", err)
	}

	if err := checkHeader(header); err != nil {
		return err
	}

	records := []map[string]string{} // not nil: no rows is [], not null
	// Read remaining rows
	for {
		row, err := csvReader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("failed to read row: %w", err)
		}

		// Create a map for the current row
		record := make(map[string]string)
		for i, value := range row {
			if i >= len(header) {
				continue
			}
			// Columns without a name share one key. Spreadsheets add empty
			// ones; a value in a second one would replace the first.
			if previous, taken := record[header[i]]; taken && (value != "" || previous != "") {
				line, _ := csvReader.FieldPos(i)
				return fmt.Errorf("line %d: more than one column has no name, and one of them holds a value", line)
			}
			record[header[i]] = value
		}
		records = append(records, record)
	}

	// Marshal the records into a JSON array
	jsonData, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal JSON: %w", err)
	}

	// Write the JSON output
	_, err = out.Write(jsonData)
	if err != nil {
		return fmt.Errorf("failed to write JSON output: %w", err)
	}
	// Add a final newline for cleaner output in terminals
	_, err = out.Write([]byte("\n"))
	return err
}
