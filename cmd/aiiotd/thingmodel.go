package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/hongheshan-svg/aiiot/internal/product"
)

// maxModelFile bounds a thing model given to a command, in bytes.
const maxModelFile = product.MaxModel

// thingModelFlag is the --model-file flag of the product commands.
type thingModelFlag struct {
	path string
	cmd  *cobra.Command
}

func (f *thingModelFlag) flags(cmd *cobra.Command) {
	f.cmd = cmd
	cmd.Flags().StringVar(&f.path, "model-file", "", "file with the thing model as JSON, - for standard input")
}

// read returns the checked model, or nil when the flag is absent.
func (f *thingModelFlag) read() (json.RawMessage, error) {
	if !f.cmd.Flags().Changed("model-file") {
		return nil, nil
	}
	in := f.cmd.InOrStdin()
	if f.path != "-" {
		file, err := os.Open(f.path)
		if err != nil {
			return nil, fmt.Errorf("--model-file: %w", err)
		}
		defer file.Close()
		in = file
	}
	raw, err := io.ReadAll(io.LimitReader(in, maxModelFile+1))
	if err == nil && len(raw) > maxModelFile {
		err = fmt.Errorf("it is larger than %d KiB", maxModelFile>>10)
	}
	if err == nil {
		raw, err = product.ParseModel(raw)
	}
	if err != nil {
		return nil, fmt.Errorf("--model-file: %w", err)
	}
	return raw, nil
}
