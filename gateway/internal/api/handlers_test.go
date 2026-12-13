package api

import (
	"context"
	"encoding/json"
	authv1 "gateway/auth/v1"
	ledgerv1 "gateway/ledger/v1"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type fakeAuthClient struct {
	users map[string]string
	token string
}

func newFakeAuthClient() *fakeAuthClient {
	return &fakeAuthClient{
		users: map[string]string{},
		token: "valid-jwt-token",
	}
}

func (f *fakeAuthClient) Register(ctx context.Context, req *authv1.RegisterRequest, opts ...grpc.CallOption) (*authv1.AuthResponse, error) {
	if !strings.Contains(req.GetEmail(), "@") || len(req.GetPassword()) < 6 {
		return nil, status.Error(codes.InvalidArgument, "некорректный email или пароль")
	}
	if _, exists := f.users[req.GetEmail()]; exists {
		return nil, status.Error(codes.AlreadyExists, "пользователь уже существует")
	}
	f.users[req.GetEmail()] = req.GetPassword()
	return &authv1.AuthResponse{UserId: int64(len(f.users)), Email: req.GetEmail(), Token: f.token}, nil
}

func (f *fakeAuthClient) Login(ctx context.Context, req *authv1.LoginRequest, opts ...grpc.CallOption) (*authv1.AuthResponse, error) {
	pass, ok := f.users[req.GetEmail()]
	if !ok || pass != req.GetPassword() {
		return nil, status.Error(codes.Unauthenticated, "неверный email или пароль")
	}
	return &authv1.AuthResponse{UserId: 1, Email: req.GetEmail(), Token: f.token}, nil
}

func (f *fakeAuthClient) ValidateToken(ctx context.Context, req *authv1.ValidateTokenRequest, opts ...grpc.CallOption) (*authv1.ValidateTokenResponse, error) {
	if req.GetToken() == f.token {
		return &authv1.ValidateTokenResponse{Valid: true, UserId: 1, Email: "user@example.com"}, nil
	}
	return &authv1.ValidateTokenResponse{Valid: false}, nil
}

type fakeLedgerClient struct {
	budgets      map[string]*ledgerv1.Budget
	transactions []*ledgerv1.Transaction
	delay        time.Duration
}

func newFakeLedgerClient() *fakeLedgerClient {
	return &fakeLedgerClient{
		budgets:      map[string]*ledgerv1.Budget{},
		transactions: []*ledgerv1.Transaction{},
	}
}

func (f *fakeLedgerClient) SetBudget(ctx context.Context, req *ledgerv1.CreateBudgetRequest, opts ...grpc.CallOption) (*ledgerv1.Budget, error) {
	if req.GetLimit() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "лимит бюджета должен быть больше нуля")
	}
	if req.GetCategory() == "" {
		return nil, status.Error(codes.InvalidArgument, "у бюджета не указана категория")
	}
	b := &ledgerv1.Budget{Category: req.GetCategory(), Limit: req.GetLimit()}
	f.budgets[b.Category] = b
	return b, nil
}

func (f *fakeLedgerClient) ListBudgets(ctx context.Context, _ *emptypb.Empty, opts ...grpc.CallOption) (*ledgerv1.ListBudgetsResponse, error) {
	list := []*ledgerv1.Budget{}
	for _, b := range f.budgets {
		list = append(list, b)
	}
	return &ledgerv1.ListBudgetsResponse{Budgets: list}, nil
}

func (f *fakeLedgerClient) AddTransaction(ctx context.Context, req *ledgerv1.CreateTransactionRequest, opts ...grpc.CallOption) (*ledgerv1.Transaction, error) {
	if req.GetAmount() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "сумма должна быть больше нуля")
	}
	if req.GetCategory() == "" || req.GetDate() == "" {
		return nil, status.Error(codes.InvalidArgument, "нужны категория и дата")
	}
	b, ok := f.budgets[req.GetCategory()]
	if ok {
		spent := 0.0
		for _, t := range f.transactions {
			if t.Category == req.GetCategory() {
				spent = spent + t.Amount
			}
		}
		if spent+req.GetAmount() > b.Limit {
			return nil, status.Error(codes.FailedPrecondition, "budget exceeded")
		}
	}
	tx := &ledgerv1.Transaction{
		Id:          int64(len(f.transactions) + 1),
		Amount:      req.GetAmount(),
		Category:    req.GetCategory(),
		Description: req.GetDescription(),
		Date:        req.GetDate(),
	}
	f.transactions = append(f.transactions, tx)
	return tx, nil
}

func (f *fakeLedgerClient) ListTransactions(ctx context.Context, _ *emptypb.Empty, opts ...grpc.CallOption) (*ledgerv1.ListTransactionsResponse, error) {
	return &ledgerv1.ListTransactionsResponse{Transactions: f.transactions}, nil
}

func (f *fakeLedgerClient) GetReportSummary(ctx context.Context, req *ledgerv1.ReportSummaryRequest, opts ...grpc.CallOption) (*ledgerv1.ReportSummaryResponse, error) {
	if f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-ctx.Done():
			return nil, status.Error(codes.DeadlineExceeded, ctx.Err().Error())
		}
	}
	totals := map[string]float64{}
	total := 0.0
	for _, t := range f.transactions {
		if t.Date >= req.GetFrom() && t.Date <= req.GetTo() {
			totals[t.Category] = totals[t.Category] + t.Amount
			total = total + t.Amount
		}
	}
	usage := []*ledgerv1.BudgetUsage{}
	for _, b := range f.budgets {
		spent := totals[b.Category]
		pct := math.Round((spent/b.Limit)*10000) / 100
		usage = append(usage, &ledgerv1.BudgetUsage{
			Category: b.Category,
			Spent:    spent,
			Limit:    b.Limit,
			Percent:  pct,
		})
	}
	return &ledgerv1.ReportSummaryResponse{
		From:        req.GetFrom(),
		To:          req.GetTo(),
		Totals:      totals,
		Total:       total,
		BudgetUsage: usage,
	}, nil
}

func (f *fakeLedgerClient) BulkImport(ctx context.Context, req *ledgerv1.BulkImportRequest, opts ...grpc.CallOption) (*ledgerv1.BulkImportResponse, error) {
	if f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-ctx.Done():
			return nil, status.Error(codes.DeadlineExceeded, ctx.Err().Error())
		}
	}
	resp := &ledgerv1.BulkImportResponse{}
	for i, item := range req.GetTransactions() {
		_, err := f.AddTransaction(ctx, item)
		if err != nil {
			resp.Rejected = resp.Rejected + 1
			st, _ := status.FromError(err)
			resp.Errors = append(resp.Errors, &ledgerv1.BulkError{
				Index: int32(i),
				Error: st.Message(),
			})
		} else {
			resp.Accepted = resp.Accepted + 1
		}
	}
	return resp, nil
}

func doRequest(router http.Handler, method, url, body, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, url, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func checkError(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) {
	if rec.Code != wantStatus {
		t.Errorf("ожидался код %d, получили %d", wantStatus, rec.Code)
	}
	if rec.Header().Get("Content-Type") != "application/json; charset=utf-8" {
		t.Errorf("неправильный Content-Type: %s", rec.Header().Get("Content-Type"))
	}

	var resp ErrorResponse
	err := json.Unmarshal(rec.Body.Bytes(), &resp)
	if err != nil || resp.Error == "" {
		t.Errorf("ожидался JSON вида {\"error\":\"...\"}, получили: %s", rec.Body.String())
	}
}

func TestPublicEndpoints(t *testing.T) {
	router := NewRouter(newFakeLedgerClient(), newFakeAuthClient(), DefaultRequestTimeout)

	rec := doRequest(router, "GET", "/ping", "", "")
	if rec.Code != http.StatusOK || rec.Body.String() != "pong" {
		t.Errorf("ожидали 200 pong, получили %d %q", rec.Code, rec.Body.String())
	}

	rec = doRequest(router, "GET", "/ready", "", "")
	if rec.Code != http.StatusOK || rec.Body.String() != "ready" {
		t.Errorf("ожидали 200 ready, получили %d %q", rec.Code, rec.Body.String())
	}

	rec = doRequest(router, "GET", "/openapi.yaml", "", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "openapi: 3.0.3") {
		t.Errorf("ожидали OpenAPI YAML, получили %d", rec.Code)
	}

	rec = doRequest(router, "GET", "/docs", "", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "swagger-ui") {
		t.Errorf("ожидали Swagger UI HTML, получили %d", rec.Code)
	}
}

func TestAuthAndJWTProtection(t *testing.T) {
	router := NewRouter(newFakeLedgerClient(), newFakeAuthClient(), DefaultRequestTimeout)

	rec := doRequest(router, "GET", "/api/budgets", "", "")
	checkError(t, rec, http.StatusUnauthorized)

	rec = doRequest(router, "GET", "/api/budgets", "", "wrong-token")
	checkError(t, rec, http.StatusUnauthorized)

	rec = doRequest(router, "POST", "/api/auth/register", `{"email":"user@example.com","password":"secret123"}`, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("ожидали 201 при регистрации, получили %d: %s", rec.Code, rec.Body.String())
	}

	var authResp AuthResponse
	json.Unmarshal(rec.Body.Bytes(), &authResp)
	if authResp.Token == "" {
		t.Fatalf("в ответе должен быть токен")
	}

	rec = doRequest(router, "POST", "/api/auth/register", `{"email":"user@example.com","password":"secret123"}`, "")
	checkError(t, rec, http.StatusConflict)

	rec = doRequest(router, "POST", "/api/auth/login", `{"email":"user@example.com","password":"wrong"}`, "")
	checkError(t, rec, http.StatusUnauthorized)

	rec = doRequest(router, "POST", "/api/auth/login", `{"email":"user@example.com","password":"secret123"}`, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("ожидали 200 при логине, получили %d", rec.Code)
	}

	rec = doRequest(router, "GET", "/api/budgets", "", authResp.Token)
	if rec.Code != http.StatusOK {
		t.Errorf("с валидным токеном ожидали 200, получили %d", rec.Code)
	}
}

func TestBudgetsAndTransactionsAPI(t *testing.T) {
	auth := newFakeAuthClient()
	router := NewRouter(newFakeLedgerClient(), auth, DefaultRequestTimeout)
	tok := auth.token

	rec := doRequest(router, "POST", "/api/budgets", `{"category":"еда","limit":1000}`, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("ожидался код 201, получили %d", rec.Code)
	}

	rec = doRequest(router, "POST", "/api/budgets", `{"category":"еда","limit":0}`, tok)
	checkError(t, rec, http.StatusBadRequest)

	rec = doRequest(router, "POST", "/api/transactions", `{"amount":450,"category":"еда","description":"ланч","date":"2026-11-01"}`, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("ожидался код 201, получили %d: %s", rec.Code, rec.Body.String())
	}

	rec = doRequest(router, "POST", "/api/transactions", `{"amount":700,"category":"еда","description":"ужин","date":"2026-11-01"}`, tok)
	checkError(t, rec, http.StatusConflict)
}

func TestCSVImportExportAndReport(t *testing.T) {
	auth := newFakeAuthClient()
	router := NewRouter(newFakeLedgerClient(), auth, DefaultRequestTimeout)
	tok := auth.token

	doRequest(router, "POST", "/api/budgets", `{"category":"еда","limit":1000}`, tok)

	csvBody := "amount,category,description,date\n400,еда,обед,2026-11-05\n250,транспорт,такси,2026-11-10\nbad,еда,сломано,2026-11-11\n700,еда,ужин,2026-11-12\n"
	req := httptest.NewRequest("POST", "/api/transactions/import.csv?workers=2", strings.NewReader(csvBody))
	req.Header.Set("Content-Type", "text/csv")
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("ожидали 200 при импорте CSV, получили %d: %s", rec.Code, rec.Body.String())
	}
	var bulk BulkImportResponse
	json.Unmarshal(rec.Body.Bytes(), &bulk)
	if bulk.Accepted != 2 || bulk.Rejected != 2 || len(bulk.Errors) != 2 {
		t.Errorf("неожиданная сводка импорта CSV: %+v", bulk)
	}

	rec = doRequest(router, "GET", "/api/transactions/export.csv", "", tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("ожидали 200 при экспорте CSV, получили %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "id,amount,category,description,date") || !strings.Contains(rec.Body.String(), "обед") {
		t.Errorf("неожиданный CSV на экспорте: %s", rec.Body.String())
	}

	rec = doRequest(router, "GET", "/api/reports/summary?from=2026-11-01&to=2026-11-30", "", tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("ожидали 200 для отчета, получили %d: %s", rec.Code, rec.Body.String())
	}
	var report ReportResponse
	json.Unmarshal(rec.Body.Bytes(), &report)
	if report.Total != 650 || len(report.BudgetUsage) != 1 || report.BudgetUsage[0].Percent != 40 {
		t.Errorf("неожиданный отчет: %+v", report)
	}
}

func TestTimeoutGRPCMapping(t *testing.T) {
	ledgerClient := newFakeLedgerClient()
	ledgerClient.delay = 200 * time.Millisecond
	auth := newFakeAuthClient()
	router := NewRouter(ledgerClient, auth, 30*time.Millisecond)

	rec := doRequest(router, "GET", "/api/reports/summary?from=2026-11-01&to=2026-11-30", "", auth.token)
	checkError(t, rec, http.StatusGatewayTimeout)
}
