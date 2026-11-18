package unit

import (
	"fmt"
	"testing"
)

func TestParseSize(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    DataSize
		wantErr bool
	}{
		// basic bytes
		{"bytes", "1B", Byte, false},
		{"bytes", "1000", 1000, false},
		{"zero", "0B", Zero, false},
		{"plain number defaults to bytes", "42", 42 * Byte, false},
		{"negative", "-1KB", -KB, false},

		// metric byte units
		{"kilobyte", "1KB", KB, false},
		{"megabyte", "2MB", 2 * MB, false},
		{"gigabyte", "3GB", 3 * GB, false},
		{"terabyte", "4TB", 4 * TB, false},

		// binary byte units
		{"kibibyte", "1KiB", KiB, false},
		{"mebibyte", "2MiB", 2 * MiB, false},
		{"gibibyte", "3GiB", 3 * GiB, false},

		// metric bit units
		{"kilobit", "8Kb", KB, false}, // 8 kilobits == 1 kilobyte
		{"megabit", "16Mb", 2 * MB, false},

		// binary bit units
		{"kibibit", "8Kib", KiB, false},
		{"mebibit", "16Mib", 2 * MiB, false},

		// whitespace handling
		{"leading space", " 1KB", KB, false},
		{"trailing space", "1KB ", KB, false},
		{"inner space", "1 KB", KB, false},

		// case insensitivity
		{"lowercase unit", "1kb", KB, false},
		{"mixed case unit", "1kib", KiB, false},
		{"mixed case unit", "1 kIb", KiB, true},

		// large values
		{"exbibyte", "1EiB", EiB, false},
		{"petabit", "8Pb", PB, false},

		// invalid formats
		{"empty", "", 0, true},
		{"no number", "KB", 0, true},
		{"no unit letters", "10_", 0, true},
		{"unknown unit", "10XB", 0, true},
		{"float not supported", "1.5GB", 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseSize(tt.input)

			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil (value=%v)", got)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if got != tt.want {
				t.Fatalf("ParseSize(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestSize_quotient(t *testing.T) {
	tests := []struct {
		name string
		d    DataSize
		u    DataSize
		want float64
	}{
		{"exact division", 1024, 1024, 1.0},
		{"fractional division", 1536, 1024, 1.5},
		{"smaller than unit", 512, 1024, 0.5},
		{"zero unit", 1, 0, 0}, // NaN check below
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.d.quotient(tt.u)
			if tt.u == 0 {
				if got == got {
					t.Fatalf("expected NaN, got %v", got)
				}
				return
			}
			if got != tt.want {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDataSize_FormatUnitString(t *testing.T) {
	tests := []struct {
		name      string
		size      DataSize
		precision int
		unit      string
		want      string
	}{
		{"zero bytes", 0, 0, "B", "0 B"},
		{"raw bytes no precision", 42, 0, "B", "42 B"},
		{"raw bytes with precision", 42, 2, "B", "42.00 B"},
		{"raw bits", 1, 0, "b", "8 b"},
		{"raw bits with precision", 1, 3, "b", "8.000 b"},
		{"metric bytes", 1500, 2, "kB", "1.50 kB"},
		{"binary bytes", 1536, 2, "KiB", "1.50 KiB"},
		{"metric bits", 1000, 2, "kb", "8.00 kb"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.size.FormatUnitString(tt.unit, tt.precision)
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDataSize_bestUnit(t *testing.T) {
	tests := []struct {
		name string
		size DataSize
		unit DataFormatUnit
		want string
	}{
		{"bytes stay bytes", 512, DataFormatBinaryByte, "B"},
		{"binary KiB", 1024, DataFormatBinaryByte, "kiB"},
		{"binary MiB", 5 * MiB, DataFormatBinaryByte, "MiB"},
		{"metric KB", 1000, DataFormatMetricByte, "kB"},
		{"metric bits", 1000, DataFormatMetricBit, "kb"},
		{"binary bits", 1024, DataFormatBinaryBit, "kib"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.size.bestUnit(tt.unit)
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDataSize_String(t *testing.T) {
	tests := []struct {
		name string
		size DataSize
		want string
	}{
		{"zero", 0, "0 B"},
		{"bytes", 42, "42 B"},
		{"KiB formatting", 1536, "1.50 kiB"},
		{"MiB formatting", 5 * MiB, "5.00 MiB"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.size.String()
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFmtFormatting(t *testing.T) {
	tests := []struct {
		name string
		fmt  string
		size DataSize
		want string
	}{
		{"binary byte verb", "%B", 1536, "1.50 kiB"},
		{"metric byte verb", "%M", 1500, "1.50 kB"},
		{"binary bit verb", "%b", 1024, "8.00 kib"},
		{"metric bit verb", "%m", 1000, "8.00 kb"},
		{"raw int", "%d", 1234, "1234"},
		{"precision override", "%.1B", 1536, "1.5 kiB"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := fmt.Sprintf(tt.fmt, tt.size)
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}
