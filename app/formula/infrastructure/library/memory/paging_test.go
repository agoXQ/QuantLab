package memory

import (
	"context"
	"encoding/json"
	lib "github.com/agoXQ/QuantLab/app/formula/domain/library"
	"testing"
	"time"
)

func TestFilteredPage(t *testing.T) {
	r := NewRepository()
	for i := int64(1); i <= 202; i++ {
		f := &lib.SavedFormula{OwnerID: 1, Name: "A", UpdatedAt: time.Unix(1, 0)}
		if i == 1 || i == 202 {
			f.Description = "ROC%_"
		}
		if i == 202 {
			f.OwnerID = 2
		}
		if err := r.Create(context.Background(), f); err != nil {
			t.Fatal(err)
		}
	}
	q := lib.ListQuery{OwnerID: 1, Limit: 5}
	if err := json.Unmarshal([]byte(`{"Keyword":"roc%_"}`), &q); err != nil {
		t.Fatal(err)
	}
	a, e := r.List(context.Background(), q)
	if e != nil || len(a) != 1 || a[0].Description != "ROC%_" {
		t.Fatalf("literal filter before paging: %d %v", len(a), e)
	}
}
