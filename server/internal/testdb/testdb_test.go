package testdb

import "testing"

func TestCheck(t *testing.T) {
	prod := "postgres://discotec:pw@localhost:5432/gestionale_db"
	cases := []struct {
		name    string
		test    string
		prod    string
		wantErr bool
	}{
		{"db di test valido", "postgres://discotec:pw@localhost:5432/gestionale_test", prod, false},
		{"maiuscole nel nome", "postgres://discotec:pw@localhost:5432/Gestionale_TEST", prod, false},
		{"DSN key=value", "host=localhost port=5432 dbname=gestionale_test user=discotec", prod, false},
		{"senza DB_URL", "postgres://discotec:pw@localhost:5432/gestionale_test", "", false},
		{"nome senza test", "postgres://discotec:pw@localhost:5432/gestionale_db", prod, true},
		{"produzione con altro utente", "postgres://altro:pw@localhost:5432/gestionale_db", prod, true},
		{"uguale a DB_URL", "postgres://discotec:pw@localhost:5432/test_db", "postgres://discotec:pw@localhost:5432/test_db", true},
		{"URL non valida", "postgres://%zz", prod, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := Check(c.test, c.prod)
			if (err != nil) != c.wantErr {
				t.Errorf("Check(%q) err = %v, wantErr %v", c.test, err, c.wantErr)
			}
		})
	}
}
