package db

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var ErrCodiceNonValido = errors.New("codice non valido")

// NormalizzaCodice porta un codice letto dal lettore (o scritto a mano) alla
// forma salvata nel gestionale: solo cifre, almeno 13, con gli zeri iniziali.
// È la stessa regola usata nella migrazione dalla V2.
func NormalizzaCodice(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", ErrCodiceNonValido
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return "", fmt.Errorf("%w: %q contiene caratteri non numerici", ErrCodiceNonValido, s)
		}
	}
	if len(s) > 14 {
		return "", fmt.Errorf("%w: %q è troppo lungo", ErrCodiceNonValido, s)
	}
	if len(s) < 13 {
		s = strings.Repeat("0", 13-len(s)) + s
	}
	return s, nil
}

// cifraControlloEAN13 calcola la cifra di controllo per le prime 12 cifre.
func cifraControlloEAN13(dodici string) int {
	somma := 0
	for i, r := range dodici {
		d := int(r - '0')
		if i%2 == 1 {
			d *= 3
		}
		somma += d
	}
	return (10 - somma%10) % 10
}

// NuovoCodiceInterno genera un EAN-13 a circolazione interna (prefisso 20) non
// ancora usato: "20" + progressivo a 10 cifre + cifra di controllo.
func NuovoCodiceInterno(ctx context.Context, q querier) (string, error) {
	for range 1000 {
		var n int64
		if err := q.QueryRow(ctx, "SELECT nextval('seq_ean_interno')").Scan(&n); err != nil {
			return "", fmt.Errorf("NuovoCodiceInterno: %w", err)
		}
		dodici := "20" + fmt.Sprintf("%010d", n)
		codice := dodici + strconv.Itoa(cifraControlloEAN13(dodici))

		var esiste bool
		if err := q.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM prodotti WHERE codice = $1)", codice).Scan(&esiste); err != nil {
			return "", fmt.Errorf("NuovoCodiceInterno: %w", err)
		}
		if !esiste {
			return codice, nil
		}
	}
	return "", errors.New("NuovoCodiceInterno: nessun codice libero dopo 1000 tentativi")
}
