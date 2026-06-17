package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"

	"github.com/hpidcock/mdtog/gdoc"
)

func main() {
	output := flag.String("o", "-", `output destination:
  -          write binary to stdout
  wl-copy    pipe directly to wl-copy (Wayland clipboard)
  <path>     write to a file`)
	flag.Parse()

	input, err := io.ReadAll(os.Stdin)
	if err != nil {
		fmt.Fprintf(os.Stderr, "mdtog: reading stdin: %v\n", err)
		os.Exit(1)
	}

	clipData, err := gdoc.ConvertMarkdown(input)
	if err != nil {
		fmt.Fprintf(os.Stderr, "mdtog: converting markdown: %v\n", err)
		os.Exit(1)
	}

	switch *output {
	case "-":
		if _, err := os.Stdout.Write(clipData); err != nil {
			fmt.Fprintf(os.Stderr, "mdtog: writing stdout: %v\n", err)
			os.Exit(1)
		}

	case "wl-copy":
		cmd := exec.Command("wl-copy", "-t", "application/x-moz-custom-clipdata")
		stdin, err := cmd.StdinPipe()
		if err != nil {
			fmt.Fprintf(os.Stderr, "mdtog: wl-copy stdin pipe: %v\n", err)
			os.Exit(1)
		}
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Start(); err != nil {
			fmt.Fprintf(os.Stderr, "mdtog: starting wl-copy: %v\n", err)
			os.Exit(1)
		}
		if _, err := stdin.Write(clipData); err != nil {
			fmt.Fprintf(os.Stderr, "mdtog: writing to wl-copy: %v\n", err)
		}
		stdin.Close()
		if err := cmd.Wait(); err != nil {
			fmt.Fprintf(os.Stderr, "mdtog: wl-copy: %v\n", err)
			os.Exit(1)
		}

	default:
		if err := os.WriteFile(*output, clipData, 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "mdtog: writing %q: %v\n", *output, err)
			os.Exit(1)
		}
	}
}
