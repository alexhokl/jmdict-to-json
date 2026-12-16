package cmd

import (
	"bufio"
	"compress/gzip"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/alexhokl/jmdict-to-json/internal/storage"
)

// maxDecompressedSize caps the decompressed XML to guard against
// decompression bombs; JMdict is far smaller than this.
const maxDecompressedSize = 2 << 30 // 2 GiB

type unzipOptions struct {
	input  string
	output string
	force  bool
}

func newUnzipCmd(a *app) *cobra.Command {
	opts := &unzipOptions{}
	cmd := &cobra.Command{
		Use:   "unzip",
		Short: "Decompress the JMdict .gz file to XML",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.unzip(cmd, opts)
		},
	}
	cmd.Flags().StringVarP(&opts.input, "input", "i", "jmdict.gz", "input .gz file")
	cmd.Flags().StringVarP(&opts.output, "output", "o", "jmdict.xml", "output XML file")
	cmd.Flags().BoolVar(&opts.force, "force", false, "overwrite the output if it exists")
	return cmd
}

func (a *app) unzip(cmd *cobra.Command, opts *unzipOptions) error {
	ctx := cmd.Context()

	in, err := a.store.Open(ctx, opts.input)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	gz, err := gzip.NewReader(bufio.NewReader(in))
	if err != nil {
		return fmt.Errorf("read %s: %w", opts.input, err)
	}

	w, err := a.store.Create(ctx, opts.output, storage.CreateOptions{Force: opts.force})
	if err != nil {
		return err
	}
	defer w.Abort()

	// Copy at most one byte past the limit so an oversized (or malicious)
	// archive is detected instead of filling the disk.
	n, err := io.CopyN(w, gz, maxDecompressedSize+1)
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("decompress %s: %w", opts.input, err)
	}
	if n > maxDecompressedSize {
		return fmt.Errorf("decompress %s: output exceeds %d bytes", opts.input, int64(maxDecompressedSize))
	}
	if err := w.Commit(); err != nil {
		return err
	}
	a.logger.Info("unzipped", "input", opts.input, "output", opts.output, "bytes", n)
	return nil
}
