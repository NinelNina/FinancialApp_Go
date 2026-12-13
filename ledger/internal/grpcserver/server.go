package grpcserver

import (
	"context"
	"errors"
	pb "ledger/ledger/v1"
	"ledger/service"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type Server struct {
	pb.UnimplementedLedgerServiceServer
	Service service.Service
}

func rpcError(err error) error {
	var validation service.ValidationError
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return status.FromContextError(err).Err()
	case errors.As(err, &validation):
		return status.Error(codes.InvalidArgument, validation.Error())
	case errors.Is(err, service.ErrBudgetExceeded):
		return status.Error(codes.FailedPrecondition, service.ErrBudgetExceeded.Error())
	default:
		return status.Error(codes.Internal, "internal server error")
	}
}

func parseTransaction(req *pb.CreateTransactionRequest) (service.Transaction, error) {
	t := req.GetTransaction()
	if t == nil {
		return service.Transaction{}, service.ValidationError{Message: "invalid transaction object"}
	}
	date, err := time.Parse(time.DateOnly, t.Date)
	if err != nil || date.Year() == 0 {
		return service.Transaction{}, service.ValidationError{Message: "date must be a valid date (YYYY-MM-DD)"}
	}
	return service.Transaction{Amount: t.Amount, Category: t.Category, Description: t.Description, Date: date}, nil
}

func transaction(t service.Transaction) *pb.Transaction {
	return &pb.Transaction{Id: int64(t.ID), Amount: t.Amount, Category: t.Category, Description: t.Description, Date: t.Date.Format(time.DateOnly)}
}

func (s *Server) AddTransaction(ctx context.Context, req *pb.CreateTransactionRequest) (*pb.Transaction, error) {
	tx, err := parseTransaction(req)
	if err != nil {
		return nil, rpcError(err)
	}
	created, err := s.Service.AddTransaction(ctx, tx)
	if err != nil {
		return nil, rpcError(err)
	}
	return transaction(created), nil
}

func (s *Server) ListTransactions(ctx context.Context, _ *emptypb.Empty) (*pb.ListTransactionsResponse, error) {
	txs, err := s.Service.ListTransactions(ctx)
	if err != nil {
		return nil, rpcError(err)
	}
	out := &pb.ListTransactionsResponse{}
	for _, tx := range txs {
		out.Transactions = append(out.Transactions, transaction(tx))
	}
	return out, nil
}

func (s *Server) SetBudget(ctx context.Context, req *pb.CreateBudgetRequest) (*pb.Budget, error) {
	b := req.GetBudget()
	if err := s.Service.SetBudget(ctx, service.Budget{Category: b.GetCategory(), Limit: b.GetLimit()}); err != nil {
		return nil, rpcError(err)
	}
	return b, nil
}

func (s *Server) ListBudgets(ctx context.Context, _ *emptypb.Empty) (*pb.ListBudgetsResponse, error) {
	budgets, err := s.Service.ListBudgets(ctx)
	if err != nil {
		return nil, rpcError(err)
	}
	out := &pb.ListBudgetsResponse{}
	for _, b := range budgets {
		out.Budgets = append(out.Budgets, &pb.Budget{Category: b.Category, Limit: b.Limit})
	}
	return out, nil
}

func (s *Server) GetReportSummary(ctx context.Context, req *pb.ReportSummaryRequest) (*pb.ReportSummaryResponse, error) {
	from, e1 := time.Parse(time.DateOnly, req.From)
	to, e2 := time.Parse(time.DateOnly, req.To)
	if e1 != nil || e2 != nil || from.Year() == 0 || to.Year() == 0 || to.Before(from) {
		return nil, status.Error(codes.InvalidArgument, "invalid date range")
	}
	report, err := s.Service.GetReportSummary(ctx, req.From, req.To)
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.ReportSummaryResponse{Total: report.Total, Totals: report.ByCategory, BudgetPercent: report.BudgetPercent}, nil
}

func (s *Server) ImportTransactions(ctx context.Context, req *pb.ImportRequest) (*pb.ImportResponse, error) {
	items := make([]service.ImportItem, len(req.Items))
	for i, row := range req.Items {
		if err := ctx.Err(); err != nil {
			return nil, rpcError(err)
		}
		items[i].Transaction, items[i].ParseError = parseTransaction(row)
	}
	return s.importItems(ctx, items, int(req.Workers))
}

func (s *Server) ImportCSV(ctx context.Context, file *pb.CSVFile) (*pb.ImportResponse, error) {
	items, err := service.ParseCSV(ctx, file.Data)
	if err != nil {
		return nil, rpcError(err)
	}
	return s.importItems(ctx, items, 1)
}

func (s *Server) ExportCSV(ctx context.Context, _ *emptypb.Empty) (*pb.CSVFile, error) {
	transactions, err := s.Service.ListTransactions(ctx)
	if err != nil {
		return nil, rpcError(err)
	}
	data, err := service.EncodeCSV(ctx, transactions)
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.CSVFile{Data: data}, nil
}

func (s *Server) importItems(ctx context.Context, items []service.ImportItem, workers int) (*pb.ImportResponse, error) {
	summary, err := s.Service.ImportTransactions(ctx, items, workers)
	if err != nil {
		return nil, rpcError(err)
	}
	out := &pb.ImportResponse{Accepted: summary.Accepted, Rejected: summary.Rejected}
	for _, e := range summary.Errors {
		out.Errors = append(out.Errors, &pb.ImportError{Index: int32(e.Index), Error: e.Error})
	}
	return out, nil
}
