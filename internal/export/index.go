// SPDX-License-Identifier: Elastic-2.0

package export

import (
	_ "embed" // The DTD.
	"encoding/xml"
	"fmt"
	"strings"
)

// dtdName is the DTD of the description standard for data handover, version 1.5, as the BZSt
// publishes it in the package of DSFinV-K 2.4. NOTICE says where it comes from.
const dtdName = "gdpdu-01-09-2004.dtd"

//go:embed gdpdu-01-09-2004.dtd
var dtd []byte

type xmlDataSet struct {
	XMLName      xml.Name    `xml:"DataSet"`
	Version      string      `xml:"Version"`
	DataSupplier xmlSupplier `xml:"DataSupplier"`
	Media        xmlMedia    `xml:"Media"`
}

type xmlSupplier struct {
	Name     string `xml:"Name"`
	Location string `xml:"Location"`
	Comment  string `xml:"Comment"`
}

type xmlMedia struct {
	Name   string     `xml:"Name"`
	Tables []xmlTable `xml:"Table"`
}

// The order of the fields is the order the DTD asks for.
type xmlTable struct {
	URL            string    `xml:"URL"`
	Name           string    `xml:"Name"`
	Description    string    `xml:"Description"`
	UTF8           struct{}  `xml:"UTF8"`
	DecimalSymbol  string    `xml:"DecimalSymbol"`
	GroupingSymbol string    `xml:"DigitGroupingSymbol"`
	Range          xmlRange  `xml:"Range"`
	Layout         xmlLayout `xml:"VariableLength"`
}

type xmlRange struct {
	From int `xml:"From"`
}

type xmlLayout struct {
	ColumnDelimiter string      `xml:"ColumnDelimiter"`
	RecordDelimiter xmlRaw      `xml:"RecordDelimiter"`
	TextEncapse     string      `xml:"TextEncapsulator"`
	Columns         []xmlColumn `xml:",any"`
}

type xmlRaw struct {
	Inner string `xml:",innerxml"`
}

type xmlColumn struct {
	XMLName      xml.Name
	Name         string      `xml:"Name"`
	Description  string      `xml:"Description,omitempty"`
	Numeric      *xmlNumeric `xml:"Numeric,omitempty"`
	AlphaNumeric *struct{}   `xml:"AlphaNumeric,omitempty"`
	Date         *xmlDate    `xml:"Date,omitempty"`
}

type xmlNumeric struct {
	Accuracy int `xml:"Accuracy,omitempty"`
}

type xmlDate struct {
	Format string `xml:"Format"`
}

// index writes index.xml for the tables.
func index(supplier, location string, tables []table) ([]byte, error) {
	set := xmlDataSet{
		Version:      "1.0",
		DataSupplier: xmlSupplier{Name: supplier, Location: location, Comment: "solobill"},
		Media:        xmlMedia{Name: "solobill"},
	}
	for _, t := range tables {
		entry := xmlTable{
			URL: t.name + ".csv", Name: t.name, Description: t.description, DecimalSymbol: ",", GroupingSymbol: ".",
			// The first line is the header row.
			Range:  xmlRange{From: 2},
			Layout: xmlLayout{ColumnDelimiter: ";", RecordDelimiter: xmlRaw{"&#13;&#10;"}, TextEncapse: `"`},
		}
		for i, c := range t.columns {
			col := xmlColumn{XMLName: xml.Name{Local: "VariableColumn"}, Name: c.name, Description: c.description}
			// The first column of a table of the database is its id.
			if i == 0 && c.name == "id" {
				col.XMLName.Local = "VariablePrimaryKey"
			}
			switch c.kind {
			case number:
				col.Numeric = &xmlNumeric{Accuracy: c.accuracy}
			case date:
				col.Date = &xmlDate{Format: "DD.MM.YYYY"}
			case text:
				col.AlphaNumeric = &struct{}{}
			}
			entry.Layout.Columns = append(entry.Layout.Columns, col)
		}
		set.Media.Tables = append(set.Media.Tables, entry)
	}
	body, err := xml.MarshalIndent(set, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("write index.xml: %w", err)
	}
	head := `<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<!DOCTYPE DataSet SYSTEM "` + dtdName + `">` + "\n"
	return []byte(strings.Join([]string{head, string(body), "\n"}, "")), nil
}
