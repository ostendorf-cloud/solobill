// SPDX-License-Identifier: Elastic-2.0

// Command samples writes the samples of internal/einvoice/sample into a folder, for the check
// e-invoice: a PDF with its XML and an XRechnung for each, and one XRechnung that is wrong.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"

	"github.com/ostendorf-cloud/solobill/internal/docpayload"
	"github.com/ostendorf-cloud/solobill/internal/einvoice"
	"github.com/ostendorf-cloud/solobill/internal/einvoice/sample"
	"github.com/ostendorf-cloud/solobill/internal/pdf"
)

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "samples:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New("give the folder to write into")
	}
	logo, err := drawn()
	if err != nil {
		return err
	}
	renderer := pdf.New(pdf.Options{})
	write := func(name string, content []byte) error {
		return os.WriteFile(filepath.Join(args[0], name), content, 0o600) //nolint:gosec // The folder of the person who runs it.
	}
	for _, s := range sample.All(logo) {
		for _, a := range einvoice.ProfilesOf(s.Document()) {
			if !a.Available {
				return fmt.Errorf("%s is no %s: %v", s.Name, a.Profile, a.Missing)
			}
		}
		content, err := renderer.RenderDocument(ctx, s.Document(), false, s.Logo)
		if err != nil {
			return fmt.Errorf("%s: %w", s.Name, err)
		}
		if err := write(s.Name+".pdf", content); err != nil {
			return err
		}
		xml, err := einvoice.WriteDocument(s.Document(), docpayload.ProfileXRechnung)
		if err != nil {
			return fmt.Errorf("%s: %w", s.Name, err)
		}
		if err := write(s.Name+".xrechnung.xml", xml); err != nil {
			return err
		}
	}
	xml, err := einvoice.Write(sample.WithoutIBAN(), docpayload.ProfileXRechnung)
	if err != nil {
		return err
	}
	return write("without-iban.bad.xml", xml)
}

// drawn is a small logo.
func drawn() ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, 120, 40))
	for x := range 120 {
		for y := range 40 {
			img.Set(x, y, color.RGBA{R: 20, G: 60, B: 140, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("draw the logo: %w", err)
	}
	return buf.Bytes(), nil
}
