package returns

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
)

// The files the GST offline tool imports for GSTR-1, one per table, with its column names in its order.
var (
	headB2B   = []string{"GSTIN/UIN of Recipient", "Receiver Name", "Invoice Number", "Invoice date", "Invoice Value", "Place Of Supply", "Reverse Charge", "Applicable % of Tax Rate", "Invoice Type", "E-Commerce GSTIN", "Rate", "Taxable Value", "Cess Amount"}
	headB2CL  = []string{"Invoice Number", "Invoice date", "Invoice Value", "Place Of Supply", "Applicable % of Tax Rate", "Rate", "Taxable Value", "Cess Amount", "E-Commerce GSTIN"}
	headCDNR  = []string{"GSTIN/UIN of Recipient", "Receiver Name", "Note Number", "Note Date", "Note Type", "Place Of Supply", "Reverse Charge", "Note Supply Type", "Note Value", "Applicable % of Tax Rate", "Rate", "Taxable Value", "Cess Amount"}
	headCDNUR = []string{"UR Type", "Note Number", "Note Date", "Note Type", "Place Of Supply", "Note Value", "Applicable % of Tax Rate", "Rate", "Taxable Value", "Cess Amount"}
	headB2CS  = []string{"Type", "Place Of Supply", "Applicable % of Tax Rate", "Rate", "Taxable Value", "Cess Amount", "E-Commerce GSTIN"}
	headHSN   = []string{"HSN", "Description", "UQC", "Total Quantity", "Total Value", "Rate", "Taxable Value", "Integrated Tax Amount", "Central Tax Amount", "State/UT Tax Amount", "Cess Amount"}
	headNil   = []string{"Description", "Nil Rated Supplies", "Exempted(other than nil rated/non GST supply)", "Non-GST Supplies"}
	headDocs  = []string{"Nature of Document", "Sr. No. From", "Sr. No. To", "Total Number", "Cancelled"}
)

// uqc is the unit as the GST portal names it.
var uqc = map[string]string{"NOS": "NOS-NUMBERS", "PRS": "PRS-PAIRS", "SET": "SET-SETS"}

// text keeps a typed name or description from being read as a spreadsheet formula when the file is opened in Excel
// or Sheets: a cell starting with =, +, - or @ gets a leading apostrophe, which the spreadsheet does not show.
func text(s string) string {
	if s != "" && strings.ContainsRune("=+-@", rune(s[0])) {
		return "'" + s
	}
	return s
}

// Rupees is paise as the tool takes money: rupees with two decimals, no symbol or commas.
func Rupees(paise int64) string {
	sign := ""
	if paise < 0 {
		sign, paise = "-", -paise
	}
	return fmt.Sprintf("%s%d.%02d", sign, paise/100, paise%100)
}

// Rate is a rate in basis points as a percentage ("5", "12").
func Rate(bp int) string { return strconv.FormatFloat(float64(bp)/100, 'f', -1, 64) }

// Place is a place of supply as the tool writes it ("03-Punjab", "35-Andaman & Nicobar Islands").
func Place(code string) string {
	return code + "-" + strings.ReplaceAll(gst.StateName(code), " and ", " & ")
}

// toolDate is a "2026-12-02" day as the tool writes it ("02-Dec-2026").
func toolDate(day string) string {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	return t.Format("02-Jan-2006")
}

// Zip is the month's GSTR-1 files in one download, named for the month.
func Zip(r Report) ([]byte, error) {
	files := []struct {
		name string
		rows [][]string
	}{
		{"b2b.csv", append([][]string{headB2B}, b2bRows(r.B2B)...)},
		{"b2cl.csv", append([][]string{headB2CL}, b2clRows(r.B2CL)...)},
		{"cdnr.csv", append([][]string{headCDNR}, cdnrRows(r.CDNR)...)},
		{"cdnur.csv", append([][]string{headCDNUR}, cdnurRows(r.CDNUR)...)},
		{"b2cs.csv", append([][]string{headB2CS}, b2csRows(r.B2CS)...)},
		{"exemp.csv", append([][]string{headNil}, nilRows(r.Nil)...)},
		{"hsn(b2b).csv", append([][]string{headHSN}, hsnCSV(r.HSNB2B)...)},
		{"hsn(b2c).csv", append([][]string{headHSN}, hsnCSV(r.HSNB2C)...)},
		{"docs.csv", append([][]string{headDocs}, docRows(r.Docs)...)},
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, f := range files {
		w, err := z.Create(f.name)
		if err != nil {
			return nil, err
		}
		c := csv.NewWriter(w)
		if err := c.WriteAll(f.rows); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func b2bRows(in []InvoiceRate) [][]string {
	out := make([][]string, 0, len(in))
	for _, r := range in {
		out = append(out, []string{r.GSTIN, text(r.Buyer), r.Number, toolDate(r.Date), Rupees(r.InvoicePaise), Place(r.POS), "N", "", "Regular B2B", "",
			Rate(r.RateBP), Rupees(r.TaxablePaise), "0.00"})
	}
	return out
}

func b2clRows(in []InvoiceRate) [][]string {
	out := make([][]string, 0, len(in))
	for _, r := range in {
		out = append(out, []string{r.Number, toolDate(r.Date), Rupees(r.InvoicePaise), Place(r.POS), "", Rate(r.RateBP), Rupees(r.TaxablePaise), "0.00", ""})
	}
	return out
}

// A credit note is note type C; one to a registered buyer is a Regular B2B supply, one to an unregistered buyer can
// only be against a B2C large invoice.
func cdnrRows(in []NoteRate) [][]string {
	out := make([][]string, 0, len(in))
	for _, r := range in {
		out = append(out, []string{r.GSTIN, text(r.Buyer), r.Number, toolDate(r.Date), "C", Place(r.POS), "N", "Regular B2B", Rupees(r.NotePaise), "",
			Rate(r.RateBP), Rupees(r.TaxablePaise), "0.00"})
	}
	return out
}

func cdnurRows(in []NoteRate) [][]string {
	out := make([][]string, 0, len(in))
	for _, r := range in {
		out = append(out, []string{"B2CL", r.Number, toolDate(r.Date), "C", Place(r.POS), Rupees(r.NotePaise), "", Rate(r.RateBP), Rupees(r.TaxablePaise), "0.00"})
	}
	return out
}

func b2csRows(in []StateRate) [][]string {
	out := make([][]string, 0, len(in))
	for _, r := range in {
		out = append(out, []string{"OE", Place(r.POS), "", Rate(r.RateBP), Rupees(r.TaxablePaise), "0.00", ""})
	}
	return out
}

func nilRows(in []NilRow) [][]string {
	out := make([][]string, 0, len(in))
	for _, r := range in {
		out = append(out, []string{r.Kind, Rupees(r.Paise), "0.00", "0.00"})
	}
	return out
}

func hsnCSV(in []HSNRow) [][]string {
	out := make([][]string, 0, len(in))
	for _, r := range in {
		unit := uqc[r.Unit]
		if unit == "" {
			unit = "OTH-OTHERS"
		}
		out = append(out, []string{r.HSN, text(r.Description), unit, strconv.Itoa(r.Quantity), Rupees(r.TotalPaise), Rate(r.RateBP), Rupees(r.TaxablePaise),
			Rupees(r.IGSTPaise), Rupees(r.CGSTPaise), Rupees(r.SGSTPaise), "0.00"})
	}
	return out
}

func docRows(in []DocRow) [][]string {
	out := make([][]string, 0, len(in))
	for _, r := range in {
		out = append(out, []string{r.Nature, r.From, r.To, strconv.Itoa(r.Total), strconv.Itoa(r.Cancelled)})
	}
	return out
}
