package e2e

import (
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
)

func checkReviewHistory(t *testing.T, db *pgx.Conn, root, owner, tenant string, id int64, reviewInput map[string]any) {
	t.Helper()
	ctx := t.Context()
	item := fmt.Sprintf("/reviews/%d", id)
	other, _ := account(t, root, "TENANT")
	call(t, owner, "POST", "/reviews", reviewInput, 403)
	call(t, other, "POST", "/reviews", reviewInput, 404)
	call(t, tenant, "POST", "/reviews", reviewInput, 201)
	call(t, tenant, "POST", "/reviews", reviewInput, 409)
	call(t, other, "GET", item, nil, 404)
	call(t, other, "DELETE", item, nil, 404)
	call(t, tenant, "PUT", item, map[string]any{"rating": 6, "comment": "Тихо"}, 422)
	call(t, tenant, "PUT", item, map[string]any{"rating": 4, "comment": "Тихо"}, 200)
	call(t, owner, "GET", item, nil, 200)
	got := decode[[]struct{ Rating int }](t, call(t, owner, "GET", "/reviews?limit=1", nil, 200))
	if len(got) != 1 || got[0].Rating != 4 {
		t.Fatalf("unexpected reviews: %+v", got)
	}
	call(t, tenant, "DELETE", item, nil, 204)
	call(t, tenant, "GET", item, nil, 404)
	var ok bool
	err := db.QueryRow(ctx, `SELECT
		 count(*) FILTER(WHERE action='INSERT' AND details->'old'='null'::jsonb AND details#>>'{new,comment}'='Прекрасно')=1
		 AND count(*) FILTER(WHERE action='UPDATE' AND details#>>'{old,rating}'='5' AND details#>>'{new,rating}'='4')=1
		 AND count(*) FILTER(WHERE action='DELETE' AND details#>>'{old,rating}'='4' AND details->'new'='null'::jsonb)=1
		 FROM audit_events WHERE entity_type='review' AND entity_id=$1`, id).Scan(&ok)
	if err != nil || !ok {
		t.Fatalf("review history missing: %v", err)
	}
}
