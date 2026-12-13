package api

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	auth "gateway/auth/v1"
	pb "gateway/ledger/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type testAccounts struct{ auth.AuthServiceClient }

func (testAccounts) Register(_ context.Context, req *auth.Credentials, _ ...grpc.CallOption) (*auth.Session, error) {
	if req.Email != "demo@example.org" {
		return nil, status.Error(codes.InvalidArgument, "invalid email")
	}
	return &auth.Session{Token: "registered", ExpiresAt: 123}, nil
}

func (testAccounts) Login(_ context.Context, req *auth.Credentials, _ ...grpc.CallOption) (*auth.Session, error) {
	if req.Password != "test-password" {
		return nil, status.Error(codes.Unauthenticated, "invalid credentials")
	}
	return &auth.Session{Token: "logged-in", ExpiresAt: 456}, nil
}

func TestSessionEndpoints(t *testing.T) {
	router := NewRouter(newFakeService(), testAccounts{}, make([]byte, 32), time.Second)
	const body = `{"email":"demo@example.org","password":"test-password"}`
	for _, tc := range []struct {
		path, body string
		code       int
		want       string
	}{
		{"/auth/register", body, 201, `"token":"registered"`},
		{"/auth/login", body, 200, `"token":"logged-in"`},
		{"/auth/register", "{}", 400, "invalid email"},
		{"/auth/login", "{}", 401, "invalid credentials"},
		{"/auth/login", "{", 400, "invalid credentials format"},
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest("POST", tc.path, strings.NewReader(tc.body)))
		checkContentType(t, rec)
		if rec.Code != tc.code || !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("%s: %d %s", tc.path, rec.Code, rec.Body)
		}
		if tc.code < 300 && rec.Header().Get("Cache-Control") != "no-store" {
			t.Error("response can be cached")
		}
	}
}

const csvData = "amount,category,description,date\n20.00,food,bread,2026-12-13\n"

func (*fakeService) ImportCSV(_ context.Context, file *pb.CSVFile, _ ...grpc.CallOption) (*pb.ImportResponse, error) {
	if string(file.Data) != csvData {
		return nil, status.Error(codes.InvalidArgument, "invalid CSV")
	}
	return &pb.ImportResponse{Accepted: 1}, nil
}

func (*fakeService) ExportCSV(context.Context, *emptypb.Empty, ...grpc.CallOption) (*pb.CSVFile, error) {
	return &pb.CSVFile{Data: []byte(csvData)}, nil
}

func TestCSVEndpoints(t *testing.T) {
	svc := newFakeService()
	const path = "/api/transactions/import.csv"
	rec := doRequest(t, svc, "POST", path, csvData)
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"accepted":1,"rejected":0,"errors":[]}` {
		t.Fatal(rec.Body)
	}
	rec = doRequest(t, svc, "POST", path, "wrong")
	if rec.Code != 400 {
		t.Fatal(rec.Code)
	}
	rec = doRequest(t, svc, "GET", "/api/transactions/export.csv", "")
	if rec.Code != 200 || rec.Body.String() != csvData || rec.Header().Get("Content-Type") != "text/csv; charset=utf-8" || !strings.Contains(rec.Header().Get("Content-Disposition"), "transactions.csv") {
		t.Fatal(rec)
	}
}
