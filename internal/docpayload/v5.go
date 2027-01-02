// SPDX-License-Identifier: Elastic-2.0

package docpayload

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Version5 freezes a document that prints an introduction above its lines. IntroductionTemplate is
// the first template that prints one.
const (
	Version5             = 5
	IntroductionTemplate = "document-v7"
	maxIntroduction      = 1000
)

// FrozenPayloadV5 adds the introduction. A document without one is issued in an earlier version.
// Its shape never changes.
type FrozenPayloadV5 struct {
	FrozenPayloadV4
	Introduction string `json:"introduction"`
}

// Current reads a payload without an introduction and without discount reasons as the newest type.
// Its Version stays.
func Current(p FrozenPayloadV3) FrozenPayloadV5 {
	return FrozenPayloadV5{FrozenPayloadV4: FrozenPayloadV4{FrozenPayloadV3: p}}
}

// errIntroduction is a payload whose version and introduction do not belong together, for example a
// version 5 payload that went through a type without the introduction.
var errIntroduction = errors.New("docpayload: version 5 and only it holds an introduction")

// CheckVersion refuses a payload that lost what its version holds, or holds more than its version.
func (p FrozenPayloadV5) CheckVersion() error {
	if p.Version != Version5 {
		if p.Introduction != "" {
			return errIntroduction
		}
		return nil
	}
	if strings.TrimSpace(p.Introduction) == "" {
		return errIntroduction
	}
	if p.Imported || (p.TemplateVersion != IntroductionTemplate && p.TemplateVersion != TemplateV8) || utf8.RuneCountInString(p.Introduction) > maxIntroduction {
		return fmt.Errorf("docpayload: invalid version 5 document")
	}
	if r := p.Reasons; r != nil && (p.Type != TypeOffer || len(r.Lines) != len(p.Lines)) {
		return fmt.Errorf("docpayload: invalid discount reasons of a version 5 document")
	}
	return nil
}

// Encode keeps the earlier formats for a document without an introduction.
func Encode(p FrozenPayloadV5) ([]byte, error) {
	if err := p.CheckVersion(); err != nil {
		return nil, err
	}
	if p.Version != Version5 {
		return encodeV4(p.FrozenPayloadV4)
	}
	data, err := json.Marshal(p)
	if err != nil {
		return nil, fmt.Errorf("encode document: %w", err)
	}
	return data, nil
}

// Read decodes each version strictly before exposing its fields to current readers.
func Read(data []byte) (FrozenPayloadV5, error) {
	var head struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return FrozenPayloadV5{}, fmt.Errorf("read version: %w", err)
	}
	if head.Version != Version5 {
		p, err := readV4(data, head.Version)
		return FrozenPayloadV5{FrozenPayloadV4: p}, err
	}
	p, err := decode[FrozenPayloadV5](data)
	if err != nil {
		return p, err
	}
	return p, p.CheckVersion()
}
