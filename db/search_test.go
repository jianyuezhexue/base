package db

import "testing"

func TestQuoteIdent(t *testing.T) {
	tests := []struct {
		name   string
		driver string
		ident  string
		want   string
	}{
		{"postgres", Postgres, "users", `"users"`},
		{"mysql", Mysql, "users", "`users`"},
		{"empty", "", "users", "`users`"},
		{"sqlite", "sqlite", "users", "`users`"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := quoteIdent(tt.driver, tt.ident); got != tt.want {
				t.Errorf("quoteIdent(%q, %q) = %s, want %s", tt.driver, tt.ident, got, tt.want)
			}
		})
	}
}

func TestQualColumn(t *testing.T) {
	wantPg := `"users"."name"`
	if got := qualColumn(Postgres, "users", "name"); got != wantPg {
		t.Errorf("qualColumn(postgres) = %s, want %s", got, wantPg)
	}
	wantMy := "`users`.`name`"
	if got := qualColumn(Mysql, "users", "name"); got != wantMy {
		t.Errorf("qualColumn(mysql) = %s, want %s", got, wantMy)
	}
}
