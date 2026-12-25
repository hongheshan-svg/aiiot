package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/hongheshan-svg/aiiot/internal/core"
)

// maxModelFile bounds a thing model given to a command, in bytes.
const maxModelFile = 256 << 10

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
		raw, err = checkThingModel(raw)
	}
	if err != nil {
		return nil, fmt.Errorf("--model-file: %w", err)
	}
	return raw, nil
}

// checkThingModel returns the model without spaces if the platform accepts it.
func checkThingModel(raw []byte) (json.RawMessage, error) {
	var out bytes.Buffer
	if err := json.Compact(&out, raw); err != nil {
		return nil, fmt.Errorf("it is not JSON: %w", err)
	}
	if !bytes.HasPrefix(out.Bytes(), []byte("{")) {
		return nil, errors.New("it must be a JSON object")
	}
	if _, err := core.ParseThingModel(out.Bytes()); err != nil {
		// A value of the wrong kind does not say whose it is: find out.
		var list struct {
			Properties []json.RawMessage `json:"properties"`
		}
		if json.Unmarshal(out.Bytes(), &list) == nil {
			for i, one := range list.Properties {
				var p core.Property
				if perr := json.Unmarshal(one, &p); perr != nil {
					var name struct {
						ID any `json:"id"`
					}
					_ = json.Unmarshal(one, &name)
					return nil, fmt.Errorf("properties[%d] (id %v): %w", i, name.ID, perr)
				}
			}
		}
		return nil, err
	}
	return out.Bytes(), nil
}
