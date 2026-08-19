// nolint
package db

import (
	"testing"
	"time"
)

func TestLocalTime_IsLessThanToday(t *testing.T) {
	now := time.Now().In(time.Local)
	tests := []struct {
		name string
		time LocalTime
		want bool
	}{
		{
			name: "Yesterday",
			time: LocalTime(now.AddDate(0, 0, -1)),
			want: true,
		},
		{
			name: "Today",
			time: LocalTime(now),
			want: true,
		},
		{
			name: "Tomorrow",
			time: LocalTime(now.AddDate(0, 0, 1)),
			want: false,
		},
		{
			name: "Zero time",
			time: LocalTime(time.Time{}),
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.time.LteToday(); got != tt.want {
				t.Errorf("LteToday() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestLocalTime_Scan(t *testing.T) {
	now := time.Date(2026, 8, 17, 10, 30, 0, 0, time.Local)
	tests := []struct {
		name string
		val  interface{}
		want time.Time
	}{
		{"nil", nil, time.Time{}},
		{"time.Time", now, now},
		{"string", "2026-08-17 10:30:00", now},
		{"bytes", []byte("2026-08-17 10:30:00"), now},
		{"empty string", "", time.Time{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var lt LocalTime
			if err := lt.Scan(tt.val); err != nil {
				t.Fatalf("Scan(%v) error: %v", tt.val, err)
			}
			if got := time.Time(lt); !got.Equal(tt.want) {
				t.Fatalf("Scan(%v) = %v, want %v", tt.val, got, tt.want)
			}
		})
	}
}

func TestLocalTime_GormDataType(t *testing.T) {
	if got := (LocalTime{}).GormDataType(); got != "time" {
		t.Errorf("LocalTime.GormDataType() = %s, want time", got)
	}
}

func TestStringArray_Scan(t *testing.T) {
	tests := []struct {
		name string
		val  interface{}
		want StringArray
	}{
		{"nil", nil, nil},
		{"bytes", []byte("a,b,c"), StringArray{"a", "b", "c"}},
		{"string", "x,y", StringArray{"x", "y"}},
		{"single", "solo", StringArray{"solo"}},
		{"empty string", "", StringArray{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var m StringArray
			if err := m.Scan(tt.val); err != nil {
				t.Fatalf("Scan(%v) error: %v", tt.val, err)
			}
			if len(m) != len(tt.want) {
				t.Fatalf("Scan(%v) = %v, want %v", tt.val, m, tt.want)
			}
			for i := range m {
				if m[i] != tt.want[i] {
					t.Fatalf("Scan(%v) = %v, want %v", tt.val, m, tt.want)
				}
			}
		})
	}
}

func TestStringArray_GormDataType(t *testing.T) {
	if got := (StringArray{}).GormDataType(); got != "text" {
		t.Errorf("StringArray.GormDataType() = %s, want text", got)
	}
}

// Value/Scan 往返:MySQL(pgx 返回 time.Time/string) 与 PostgreSQL 数据流一致。
func TestLocalTime_ValueScanRoundTrip(t *testing.T) {
	lt := LocalTime(time.Date(2026, 8, 17, 10, 30, 0, 0, time.UTC))
	v, err := lt.Value()
	if err != nil {
		t.Fatal(err)
	}
	var back LocalTime
	if err := back.Scan(v); err != nil {
		t.Fatal(err)
	}
	if !time.Time(back).Equal(time.Time(lt)) {
		t.Errorf("round trip = %v, want %v", time.Time(back), time.Time(lt))
	}
}

func TestStringArray_ValueScanRoundTrip(t *testing.T) {
	sa := StringArray{"a", "b", "c"}
	v, err := sa.Value()
	if err != nil {
		t.Fatal(err)
	}
	var back StringArray
	if err := back.Scan(v); err != nil {
		t.Fatal(err)
	}
	if len(back) != 3 || back[0] != "a" || back[1] != "b" || back[2] != "c" {
		t.Errorf("round trip = %v, want %v", back, sa)
	}
}
