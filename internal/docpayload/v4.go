// SPDX-License-Identifier: Elastic-2.0

package docpayload

import (
	"encoding/json"
	"fmt"
)

// Version4 and QuoteTemplate freeze discount reasons on quotes.
const (
	Version4      = 4
	QuoteTemplate = "document-v6"
)

// DiscountReasons uses the same order as Lines. A nil entry leaves the reason out.
type DiscountReasons struct {
	Document *string   `json:"document,omitempty"`
	Lines    []*string `json:"lines"`
}

// FrozenPayloadV4 adds explanations only to quotes that have them.
type FrozenPayloadV4 struct {
	FrozenPayloadV3
	Reasons *DiscountReasons `json:"discount_reasons,omitempty"`
}

func (p FrozenPayloadV4) checkReasons() error {
	if p.Type != TypeOffer || p.Imported || p.TemplateVersion != QuoteTemplate || p.Reasons == nil || len(p.Reasons.Lines) != len(p.Lines) {
		return fmt.Errorf("docpayload: invalid version 4 quote")
	}
	return nil
}

// Encode keeps earlier formats when no reasons are present.
func Encode(p FrozenPayloadV4) ([]byte, error) {
	if p.Version != Version4 && p.Reasons == nil {
		return Marshal(p.FrozenPayloadV3)
	}
	if p.Version != Version4 {
		return nil, fmt.Errorf("docpayload: discount reasons require version 4")
	}
	if err := p.checkReasons(); err != nil {
		return nil, err
	}
	data, err := json.Marshal(p)
	if err != nil {
		return nil, fmt.Errorf("encode quote: %w", err)
	}
	return data, nil
}

// Read decodes each version strictly before exposing its fields to current readers.
func Read(data []byte) (FrozenPayloadV4, error) {
	var head struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return FrozenPayloadV4{}, fmt.Errorf("read version: %w", err)
	}
	if head.Version != Version4 {
		p, err := Unmarshal(data)
		return FrozenPayloadV4{FrozenPayloadV3: p}, err
	}
	p, err := decode[FrozenPayloadV4](data)
	if err != nil {
		return p, err
	}
	return p, p.checkReasons()
}
