package api

import (
	"context"
	pb "gateway/ledger/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/status"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func (s *fakeService) ImportTransactions(ctx context.Context, r *pb.ImportRequest, _ ...grpc.CallOption) (*pb.ImportResponse, error) {
	if len(r.Items) == 0 {
		return &pb.ImportResponse{}, nil
	}
	if r.Items[0].Transaction.Category == "slow" {
		<-ctx.Done()
		return nil, status.FromContextError(ctx.Err()).Err()
	}
	if r.Workers != 2 || len(r.Items) != 3 || r.Items[1].Transaction.Date != "bad" {
		return nil, context.Canceled
	}
	return &pb.ImportResponse{Accepted: 1, Rejected: 2, Errors: []*pb.ImportError{{Index: 1, Error: "date must be a valid date (YYYY-MM-DD)"}, {Index: 2, Error: "amount must be greater than zero"}}}, nil
}

func TestImportAPI(t *testing.T) {
	svc := newFakeService()
	const path = "/api/transactions/bulk"
	for _, tc := range []struct {
		query, body string
		status      int
		want        string
	}{
		{"?workers=2", `[{"amount":3,"category":"food","date":"2026-01-01"},{"date":"bad"},{"amount":0,"category":"food","date":"2026-01-01"}]`, 200, `{"accepted":1,"rejected":2,"errors":[{"index":1,"error":"date must be a valid date (YYYY-MM-DD)"},{"index":2,"error":"amount must be greater than zero"}]}`},
		{"", "[]", 200, `{"accepted":0,"rejected":0,"errors":[]}`},
		{"", "null", 400, "error"},
		{"", "{}", 400, "error"},
		{"", "[] []", 400, "error"},
		{"?workers=0", "[]", 400, "error"},
		{"?workers=33", "[]", 400, "error"},
		{"?workers=x", "[]", 400, "error"},
	} {
		rec := doRequest(t, svc, "POST", path+tc.query, tc.body)
		checkContentType(t, rec)
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("%s %s: %d %s", tc.query, tc.body, rec.Code, rec.Body)
		}
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", path, strings.NewReader(`[{"amount":1,"category":"slow","date":"2026-01-01"}]`))
	NewRouterWithTimeout(svc, 10*time.Millisecond).ServeHTTP(rec, req)
	if rec.Code != 504 || !strings.Contains(rec.Body.String(), "request timed out or canceled") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}
