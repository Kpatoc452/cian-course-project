// Command data loads the demo portfolio or imports apartment records atomically.
package main

import (
	"context"
	_ "embed"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"cian/internal/entity"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

//go:embed seed.sql
var seedSQL string

const (
	timeout          = 2 * time.Minute
	minPasswordBytes = 8
	maxFileBytes     = 16 << 20
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := run(ctx, os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, args []string) error {
	var load func(pgx.Tx) error
	switch {
	case len(args) == 1 && args[0] == "seed":
		password := os.Getenv("DEMO_PASSWORD")
		if len(password) < minPasswordBytes {
			return errors.New("set DEMO_PASSWORD (8–72 bytes)")
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		load = func(tx pgx.Tx) error { return seed(ctx, tx, string(hash)) }
	case len(args) == 2 && args[0] == "import":
		f, err := os.Open(args[1])
		if err != nil {
			return err
		}
		defer f.Close()
		rows, err := parseCSV(f)
		if err != nil {
			return err
		}
		load = func(tx pgx.Tx) error { return insertApartments(ctx, tx, rows) }
	default:
		return errors.New("usage: data seed | data import FILE.csv")
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("set DATABASE_URL to a migrated database")
	}
	db, err := pgx.Connect(ctx, url)
	if err != nil {
		return err
	}
	defer db.Close(context.Background())
	if err = pgx.BeginFunc(ctx, db, load); err != nil {
		return err
	}
	fmt.Println("load committed")
	return nil
}

func seed(ctx context.Context, tx pgx.Tx, hash string) error {
	// A uniqueness conflict aborts the entire load, including when rerun.
	_, err := tx.Exec(ctx, `INSERT INTO users(email,password_hash,full_name,role,created_at)
 SELECT 'owner-'||n||'@example.test',$1,'Арендодатель '||n,'LANDLORD',timestamptz '2025-11-01 09:00+03'
 FROM generate_series(1,4) n
 UNION ALL
 SELECT 'tenant-'||n||'@example.test',$1,'Арендатор '||n,'TENANT',timestamptz '2025-11-01 09:00+03'
 FROM generate_series(1,60) n`, hash)
	if err != nil {
		return fmt.Errorf("create demo accounts: %w", err)
	}
	_, err = tx.Exec(ctx, seedSQL)
	return err
}

type apartmentRow struct {
	line  int
	owner string
	entity.ApartmentDetails
}

func parseCSV(input io.Reader) ([]apartmentRow, error) {
	limited := &io.LimitedReader{R: input, N: maxFileBytes + 1}
	r := csv.NewReader(limited)
	header, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("read header: %w", err)
	}
	header[0] = strings.TrimPrefix(header[0], "\uFEFF")
	if !slices.Equal(header, []string{"owner_email", "city", "address", "rooms", "area_m2", "description"}) {
		return nil, errors.New("expected owner_email,city,address,rooms,area_m2,description")
	}
	var rows []apartmentRow
	for {
		fields, err := r.Read()
		if limited.N == 0 {
			return nil, errors.New("CSV exceeds 16 MiB")
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		line, _ := r.FieldPos(0)
		for _, s := range fields {
			if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
				return nil, fmt.Errorf("line %d: invalid text", line)
			}
		}
		rooms, err := strconv.Atoi(fields[3])
		if err != nil {
			return nil, fmt.Errorf("line %d: invalid rooms", line)
		}
		area, err := strconv.Atoi(fields[4])
		if err != nil {
			return nil, fmt.Errorf("line %d: invalid area_m2", line)
		}
		owner := strings.ToLower(strings.TrimSpace(fields[0]))
		details := entity.ApartmentDetails{City: fields[1], Address: fields[2], Rooms: rooms, AreaM2: area, Description: fields[5]}.Normalized()
		if owner == "" || !details.Valid() {
			return nil, fmt.Errorf("line %d: invalid owner or apartment details", line)
		}
		rows = append(rows, apartmentRow{line, owner, details})
	}
	if len(rows) == 0 {
		return nil, errors.New("no apartment rows")
	}
	return rows, nil
}

func insertApartments(ctx context.Context, tx pgx.Tx, rows []apartmentRow) error {
	const query = `WITH owner AS (
 SELECT id FROM users WHERE email=$1 AND role='LANDLORD' AND NOT blocked FOR SHARE
 ), inserted AS (
 INSERT INTO apartments(landlord_id,city,address,rooms,area_m2,description)
 SELECT id,$2,$3,$4,$5,$6 FROM owner RETURNING id
 )
 INSERT INTO audit_events(action,entity_type,entity_id) SELECT 'APARTMENT_IMPORTED','apartment',id FROM inserted`
	var batch pgx.Batch
	for _, row := range rows {
		batch.Queue(query, row.owner, row.City, row.Address, row.Rooms, row.AreaM2, row.Description)
	}
	results := tx.SendBatch(ctx, &batch)
	defer results.Close()
	for _, row := range rows {
		tag, err := results.Exec()
		if err != nil {
			return fmt.Errorf("line %d: %w", row.line, err)
		}
		if tag.RowsAffected() != 1 {
			return fmt.Errorf("line %d: active landlord not found", row.line)
		}
	}
	return results.Close()
}
