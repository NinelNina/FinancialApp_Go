package ledger

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"ledger/internal/grpcserver"
	pb "ledger/ledger/v1"
	"ledger/service"

	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/emptypb"
)

func TestLedgerRPC(t *testing.T) {
	key := make([]byte, 32)
	listener := bufconn.Listen(1 << 20)
	server := grpc.NewServer(grpc.UnaryInterceptor(grpcserver.Authorize(key)))
	b := newTestBudgetRepository()
	svc := service.New(b, &testExpenseRepository{budgets: b}, nil)
	pb.RegisterLedgerServiceServer(server, &grpcserver.Server{Service: svc})
	go server.Serve(listener)
	defer server.Stop()
	conn, err := grpc.NewClient("passthrough:///ledger", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	client := pb.NewLedgerServiceClient(conn)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	empty := &emptypb.Empty{}
	for _, c := range []context.Context{ctx, metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer invalid")} {
		if _, err := client.ListBudgets(c, empty); status.Code(err) != codes.Unauthenticated {
			t.Fatalf("missing or invalid JWT: %v", err)
		}
	}
	claims := jwt.RegisteredClaims{Subject: "test", Issuer: "cashapp-auth", Audience: jwt.ClaimStrings{"cashapp"}, ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token)
	if _, err := client.SetBudget(ctx, &pb.CreateBudgetRequest{}); status.Code(err) != codes.InvalidArgument {
		t.Fatal(err)
	}
	budget := &pb.Budget{Category: "food", Limit: 100}
	if _, err := client.SetBudget(ctx, &pb.CreateBudgetRequest{Budget: budget}); err != nil {
		t.Fatal(err)
	}
	limits, err := client.ListBudgets(ctx, empty)
	if err != nil || len(limits.Budgets) != 1 || limits.Budgets[0].Limit != 100 {
		t.Fatal(limits, err)
	}
	const date = "2026-12-13"
	tx := &pb.CreateTransactionRequest{Transaction: &pb.Transaction{Amount: 60, Category: "food", Date: date}}
	created, err := client.AddTransaction(ctx, tx)
	if err != nil || created.Id != 1 || created.Date != date {
		t.Fatal(created, err)
	}
	if _, err := client.AddTransaction(ctx, tx); status.Code(err) != codes.FailedPrecondition {
		t.Fatal(err)
	}
	if _, err := client.AddTransaction(ctx, &pb.CreateTransactionRequest{}); status.Code(err) != codes.InvalidArgument {
		t.Fatal(err)
	}
	if _, err := client.ImportCSV(ctx, &pb.CSVFile{}); status.Code(err) != codes.InvalidArgument {
		t.Fatal(err)
	}
	csv, err := client.ImportCSV(ctx, &pb.CSVFile{Data: []byte("amount,category,description,date\n20,food,bread,2026-12-13\nbad,food,,2026-12-13\n")})
	if err != nil || csv.Accepted != 1 || csv.Rejected != 1 || len(csv.Errors) != 1 || csv.Errors[0].Index != 1 {
		t.Fatal(csv, err)
	}
	bulk, err := client.ImportTransactions(ctx, &pb.ImportRequest{Workers: 2, Items: []*pb.CreateTransactionRequest{tx, {Transaction: &pb.Transaction{Date: "bad"}}}})
	if err != nil || bulk.Accepted != 0 || bulk.Rejected != 2 {
		t.Fatal(bulk, err)
	}
	rows, err := client.ListTransactions(ctx, empty)
	if err != nil || len(rows.Transactions) != 2 {
		t.Fatal(rows, err)
	}
	file, err := client.ExportCSV(ctx, empty)
	if err != nil || !strings.Contains(string(file.Data), "20.00,food,bread,2026-12-13") {
		t.Fatal(file, err)
	}
	if _, err := client.GetReportSummary(ctx, &pb.ReportSummaryRequest{From: date, To: "2026-12-12"}); status.Code(err) != codes.InvalidArgument {
		t.Fatal(err)
	}
	report, err := client.GetReportSummary(ctx, &pb.ReportSummaryRequest{From: date, To: date})
	if err != nil || report.Total != 80 || report.Totals["food"] != 80 || report.BudgetPercent["food"] != 80 {
		t.Fatal(report, err)
	}
}
