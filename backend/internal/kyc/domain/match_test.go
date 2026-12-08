package domain

import (
	"errors"
	"testing"
)

func TestNamesMatch(t *testing.T) {
	for _, tc := range []struct {
		recFirst, recLast, first, last string
		firstOK, lastOK                bool
	}{
		{"JOHN", "MUSA", "john", "musa", true, true},
		{"John", "Musa", "Musa", "John", true, true}, // swapped order
		{"John", "Musa", "  John ", "Musa ", true, true},
		{"John", "Musa", "Jon", "Musa", false, true},
		{"John", "Musa", "John", "Obi", true, false},
		{"Mary  Ann", "Musa", "mary ann", "musa", true, true}, // inner spaces collapsed
	} {
		f, l := NamesMatch(tc.recFirst, tc.recLast, tc.first, tc.last)
		if f != tc.firstOK || l != tc.lastOK {
			t.Errorf("NamesMatch(%q,%q,%q,%q) = %v,%v; want %v,%v", tc.recFirst, tc.recLast, tc.first, tc.last, f, l, tc.firstOK, tc.lastOK)
		}
	}
}

func TestNormalizePhone(t *testing.T) {
	for raw, want := range map[string]string{
		"08031234567":       "+2348031234567",
		"0803 123 4567":     "+2348031234567",
		"+234-803-123-4567": "+2348031234567",
		"2348031234567":     "+2348031234567",
		"+2348031234567":    "+2348031234567",
		"09012345678":       "+2349012345678",
	} {
		got, err := NormalizePhone("NG", raw)
		if err != nil || got != want {
			t.Errorf("NormalizePhone(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	for _, raw := range []string{"", "012345678", "0603123456", "08031234567890", "abc"} {
		if _, err := NormalizePhone("NG", raw); !errors.Is(err, ErrInvalidPhone) {
			t.Errorf("NormalizePhone(%q) err = %v, want ErrInvalidPhone", raw, err)
		}
	}
	if _, err := NormalizePhone("GH", "0241234567"); !errors.Is(err, ErrUnsupportedCountry) {
		t.Errorf("GH err = %v, want ErrUnsupportedCountry", err)
	}
}

func TestValidateIDNumber(t *testing.T) {
	for in, ok := range map[string]bool{
		"70123456789": true, " 70123456789 ": true, "7012345678": false, "7012345678a": false, "": false,
	} {
		got, err := ValidateIDNumber(in)
		if ok && (err != nil || got != "70123456789") {
			t.Errorf("ValidateIDNumber(%q) = %q, %v", in, got, err)
		}
		if !ok && !errors.Is(err, ErrInvalidIDNumber) {
			t.Errorf("ValidateIDNumber(%q) err = %v, want ErrInvalidIDNumber", in, err)
		}
	}
	if _, err := ParseIDType("passport"); err == nil {
		t.Error("ParseIDType(passport) accepted")
	}
	if got, err := ParseIDType("nin"); err != nil || got != IDTypeNIN {
		t.Errorf("ParseIDType(nin) = %v, %v", got, err)
	}
}

func TestMasking(t *testing.T) {
	if got := MaskID("6789"); got != "*******6789" {
		t.Errorf("MaskID = %q", got)
	}
	if got := MaskPhone("+2348031234567"); got != "+234******4567" {
		t.Errorf("MaskPhone = %q", got)
	}
	if got := MaskID(""); got != "" {
		t.Errorf("MaskID(empty) = %q", got)
	}
}
