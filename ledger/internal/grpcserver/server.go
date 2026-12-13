package grpcserver

import (
	"context"
	"errors"
	"ledger/internal/domain"
	"ledger/internal/service"
	ledgerv1 "ledger/ledger/v1"
	"log"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type Server struct {
	ledgerv1.UnimplementedLedgerServiceServer
	svc service.Service
}

func New(svc service.Service) *Server {
	return &Server{svc: svc}
}

func mapError(err error) error {
	if errors.Is(err, domain.ErrBudgetExceeded) {
		return status.Error(codes.FailedPrecondition, "budget exceeded")
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return status.Error(codes.DeadlineExceeded, err.Error())
	}
	if errors.Is(err, context.Canceled) {
		return status.Error(codes.Canceled, err.Error())
	}
	log.Println("внутренняя ошибка gRPC-сервера:", err)
	return status.Error(codes.Internal, "внутренняя ошибка сервера")
}

func toProtoTransaction(tx domain.Transaction) *ledgerv1.Transaction {
	return &ledgerv1.Transaction{
		Id:          int64(tx.ID),
		Amount:      tx.Amount,
		Category:    tx.Category,
		Description: tx.Description,
		Date:        tx.Date,
	}
}

func toProtoBudget(b domain.Budget) *ledgerv1.Budget {
	return &ledgerv1.Budget{
		Category: b.Category,
		Limit:    b.Limit,
	}
}

func (s *Server) AddTransaction(ctx context.Context, req *ledgerv1.CreateTransactionRequest) (*ledgerv1.Transaction, error) {
	tx := domain.Transaction{
		Amount:      req.GetAmount(),
		Category:    req.GetCategory(),
		Description: req.GetDescription(),
		Date:        req.GetDate(),
	}
	err := tx.Validate()
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	created, err := s.svc.AddTransaction(ctx, tx)
	if err != nil {
		return nil, mapError(err)
	}
	return toProtoTransaction(created), nil
}

func (s *Server) ListTransactions(ctx context.Context, _ *emptypb.Empty) (*ledgerv1.ListTransactionsResponse, error) {
	list, err := s.svc.ListTransactions(ctx)
	if err != nil {
		return nil, mapError(err)
	}

	resp := &ledgerv1.ListTransactionsResponse{
		Transactions: make([]*ledgerv1.Transaction, 0, len(list)),
	}
	for _, tx := range list {
		resp.Transactions = append(resp.Transactions, toProtoTransaction(tx))
	}
	return resp, nil
}

func (s *Server) SetBudget(ctx context.Context, req *ledgerv1.CreateBudgetRequest) (*ledgerv1.Budget, error) {
	b := domain.Budget{
		Category: req.GetCategory(),
		Limit:    req.GetLimit(),
	}
	err := b.Validate()
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	err = s.svc.SetBudget(ctx, b)
	if err != nil {
		return nil, mapError(err)
	}
	return toProtoBudget(b), nil
}

func (s *Server) ListBudgets(ctx context.Context, _ *emptypb.Empty) (*ledgerv1.ListBudgetsResponse, error) {
	list, err := s.svc.ListBudgets(ctx)
	if err != nil {
		return nil, mapError(err)
	}

	resp := &ledgerv1.ListBudgetsResponse{
		Budgets: make([]*ledgerv1.Budget, 0, len(list)),
	}
	for _, b := range list {
		resp.Budgets = append(resp.Budgets, toProtoBudget(b))
	}
	return resp, nil
}

func (s *Server) GetReportSummary(ctx context.Context, req *ledgerv1.ReportSummaryRequest) (*ledgerv1.ReportSummaryResponse, error) {
	if req.GetFrom() == "" || req.GetTo() == "" {
		return nil, status.Error(codes.InvalidArgument, "нужны параметры from и to")
	}

	report, err := s.svc.GetReportSummary(ctx, req.GetFrom(), req.GetTo())
	if err != nil {
		return nil, mapError(err)
	}

	usage := make([]*ledgerv1.BudgetUsage, 0, len(report.BudgetUsage))
	for _, u := range report.BudgetUsage {
		usage = append(usage, &ledgerv1.BudgetUsage{
			Category: u.Category,
			Spent:    u.Spent,
			Limit:    u.Limit,
			Percent:  u.Percent,
		})
	}

	return &ledgerv1.ReportSummaryResponse{
		From:        report.From,
		To:          report.To,
		Totals:      report.ByCategory,
		Total:       report.Total,
		BudgetUsage: usage,
	}, nil
}

func (s *Server) BulkImport(ctx context.Context, req *ledgerv1.BulkImportRequest) (*ledgerv1.BulkImportResponse, error) {
	txs := make([]domain.Transaction, 0, len(req.GetTransactions()))
	for _, item := range req.GetTransactions() {
		txs = append(txs, domain.Transaction{
			Amount:      item.GetAmount(),
			Category:    item.GetCategory(),
			Description: item.GetDescription(),
			Date:        item.GetDate(),
		})
	}

	res, err := s.svc.BulkImport(ctx, txs, int(req.GetWorkers()))
	if err != nil {
		return nil, mapError(err)
	}

	errs := make([]*ledgerv1.BulkError, 0, len(res.Errors))
	for _, e := range res.Errors {
		errs = append(errs, &ledgerv1.BulkError{
			Index: int32(e.Index),
			Error: e.Error,
		})
	}

	return &ledgerv1.BulkImportResponse{
		Accepted: int32(res.Accepted),
		Rejected: int32(res.Rejected),
		Errors:   errs,
	}, nil
}
