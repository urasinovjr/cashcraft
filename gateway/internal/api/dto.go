package api

import ledgerv1 "gateway/ledger/v1"

type AuthRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type AuthResponse struct {
	UserID int64  `json:"user_id"`
	Email  string `json:"email"`
	Token  string `json:"token"`
}

type CreateTransactionRequest struct {
	Amount      float64 `json:"amount"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
	Date        string  `json:"date"`
}

type TransactionResponse struct {
	ID          int     `json:"id"`
	Amount      float64 `json:"amount"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
	Date        string  `json:"date"`
}

type CreateBudgetRequest struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
}

type BudgetResponse struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
}

type BudgetUsageResponse struct {
	Category string  `json:"category"`
	Spent    float64 `json:"spent"`
	Limit    float64 `json:"limit"`
	Percent  float64 `json:"percent"`
}

type ReportResponse struct {
	From        string                `json:"from"`
	To          string                `json:"to"`
	ByCategory  map[string]float64    `json:"by_category"`
	BudgetUsage []BudgetUsageResponse `json:"budget_usage"`
	Total       float64               `json:"total"`
}

type BulkErrorResponse struct {
	Index int    `json:"index"`
	Error string `json:"error"`
}

type BulkImportResponse struct {
	Accepted int                 `json:"accepted"`
	Rejected int                 `json:"rejected"`
	Errors   []BulkErrorResponse `json:"errors"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}

func toProtoTransactionRequest(req CreateTransactionRequest) *ledgerv1.CreateTransactionRequest {
	return &ledgerv1.CreateTransactionRequest{
		Amount:      req.Amount,
		Category:    req.Category,
		Description: req.Description,
		Date:        req.Date,
	}
}

func toTransactionResponse(tx *ledgerv1.Transaction) TransactionResponse {
	return TransactionResponse{
		ID:          int(tx.GetId()),
		Amount:      tx.GetAmount(),
		Category:    tx.GetCategory(),
		Description: tx.GetDescription(),
		Date:        tx.GetDate(),
	}
}

func toBudgetResponse(b *ledgerv1.Budget) BudgetResponse {
	return BudgetResponse{
		Category: b.GetCategory(),
		Limit:    b.GetLimit(),
	}
}

func toReportResponse(r *ledgerv1.ReportSummaryResponse) ReportResponse {
	totals := r.GetTotals()
	if totals == nil {
		totals = map[string]float64{}
	}
	usage := []BudgetUsageResponse{}
	for _, u := range r.GetBudgetUsage() {
		usage = append(usage, BudgetUsageResponse{
			Category: u.GetCategory(),
			Spent:    u.GetSpent(),
			Limit:    u.GetLimit(),
			Percent:  u.GetPercent(),
		})
	}
	return ReportResponse{
		From:        r.GetFrom(),
		To:          r.GetTo(),
		ByCategory:  totals,
		BudgetUsage: usage,
		Total:       r.GetTotal(),
	}
}

func toBulkImportResponse(r *ledgerv1.BulkImportResponse) BulkImportResponse {
	errs := []BulkErrorResponse{}
	for _, e := range r.GetErrors() {
		errs = append(errs, BulkErrorResponse{
			Index: int(e.GetIndex()),
			Error: e.GetError(),
		})
	}
	return BulkImportResponse{
		Accepted: int(r.GetAccepted()),
		Rejected: int(r.GetRejected()),
		Errors:   errs,
	}
}
