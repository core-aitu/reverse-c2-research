// telemetry-audit is a read-only analyzer for synthetic laboratory event files.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"time"
)

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("telemetry-audit", flag.ContinueOnError)
	flags.SetOutput(stderr)
	input := flags.String("input", "-", "synthetic JSON event file, or - for stdin")
	exportPath := flags.String("export-events", "", "export synthetic events to a new, round-trip verified JSON file")
	diagnosticsOut := flags.String("diagnostics-out", "", "write aggregate diagnostics to a new local JSON file")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments")
	}
	var diag *offlineDiagnostics
	if *diagnosticsOut != "" {
		f, err := os.OpenFile(*diagnosticsOut, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return fmt.Errorf("cannot create diagnostics output: %w", err)
		}
		diag = newOfflineDiagnostics()
		defer func() {
			writeErr := diag.write(f)
			closeErr := f.Close()
			if writeErr != nil || closeErr != nil {
				fmt.Fprintln(stderr, "telemetry-audit: could not finish writing diagnostics")
			}
		}()
	}
	reader := stdin
	if *input != "-" {
		file, err := os.Open(*input)
		if err != nil {
			if diag != nil {
				diag.InputOpenErr++
			}
			return err
		}
		defer file.Close()
		reader = file
	}
	begin := time.Now()
	file, err := parseEvents(reader)
	if diag != nil {
		code := ""
		if err != nil {
			code = "parse_failed"
		}
		diag.Parse.add(time.Since(begin), code)
	}
	if err != nil {
		return err
	}
	if *exportPath != "" {
		begin = time.Now()
		code, err := exportEvents(*exportPath, file)
		if diag != nil {
			diag.Export.add(time.Since(begin), code)
		}
		if err != nil {
			return fmt.Errorf("event export: %w", err)
		}
	}
	begin = time.Now()
	report := buildReport(file)
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	err = enc.Encode(report)
	if diag != nil {
		code := ""
		if err != nil {
			code = "report_write_failed"
		}
		diag.Report.add(time.Since(begin), code)
	}
	return err
}

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		if err == flag.ErrHelp {
			return
		}
		fmt.Fprintln(os.Stderr, "telemetry-audit:", err)
		os.Exit(1)
	}
}
