package api

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	authv1 "gateway/auth/v1"
	ledgerv1 "gateway/ledger/v1"
	"io"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type Handler struct {
	ledgerClient ledgerv1.LedgerServiceClient
	authClient   authv1.AuthServiceClient
}

func NewHandler(ledgerClient ledgerv1.LedgerServiceClient, authClient authv1.AuthServiceClient) *Handler {
	return &Handler{
		ledgerClient: ledgerClient,
		authClient:   authClient,
	}
}

func NewRouter(ledgerClient ledgerv1.LedgerServiceClient, authClient authv1.AuthServiceClient, timeout time.Duration) http.Handler {
	if timeout <= 0 {
		timeout = DefaultRequestTimeout
	}
	h := NewHandler(ledgerClient, authClient)
	auth := func(fn http.HandlerFunc) http.HandlerFunc {
		return JWTAuth(authClient, fn)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /ping", ping)
	mux.HandleFunc("GET /ready", h.ready)
	mux.HandleFunc("GET /openapi.yaml", serveOpenAPI)
	mux.HandleFunc("GET /docs", serveDocs)

	mux.HandleFunc("POST /api/auth/register", h.register)
	mux.HandleFunc("POST /api/auth/login", h.login)

	mux.HandleFunc("POST /api/transactions", auth(h.createTransaction))
	mux.HandleFunc("POST /api/transactions/bulk", auth(h.bulkCreateTransactions))
	mux.HandleFunc("POST /api/transactions/import.csv", auth(h.importTransactionsCSV))
	mux.HandleFunc("GET /api/transactions/export.csv", auth(h.exportTransactionsCSV))
	mux.HandleFunc("GET /api/transactions", auth(h.listTransactions))
	mux.HandleFunc("POST /api/budgets", auth(h.createBudget))
	mux.HandleFunc("GET /api/budgets", auth(h.listBudgets))
	mux.HandleFunc("GET /api/reports/summary", auth(h.reportSummary))
	mux.HandleFunc("/", notFound)

	return Timeout(timeout, mux)
}

func writeJSON(w http.ResponseWriter, statusCode int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, statusCode int, message string) {
	writeJSON(w, statusCode, ErrorResponse{Error: message})
}

func writeGRPCError(w http.ResponseWriter, ctx context.Context, err error) {
	st, ok := status.FromError(err)
	if ok {
		switch st.Code() {
		case codes.InvalidArgument:
			writeError(w, http.StatusBadRequest, st.Message())
			return
		case codes.Unauthenticated:
			writeError(w, http.StatusUnauthorized, st.Message())
			return
		case codes.AlreadyExists, codes.FailedPrecondition, codes.Aborted:
			writeError(w, http.StatusConflict, st.Message())
			return
		case codes.DeadlineExceeded, codes.Canceled:
			writeError(w, http.StatusGatewayTimeout, "превышено время ожидания запроса")
			return
		}
	}

	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || ctx.Err() != nil {
		writeError(w, http.StatusGatewayTimeout, "превышено время ожидания запроса")
		return
	}

	log.Println("ошибка gRPC-вызова:", err)
	writeError(w, http.StatusInternalServerError, "внутренняя ошибка сервера")
}

func (h *Handler) ready(w http.ResponseWriter, r *http.Request) {
	_, err := h.ledgerClient.ListBudgets(r.Context(), &emptypb.Empty{})
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "service not ready")
		return
	}
	_, err = h.authClient.ValidateToken(r.Context(), &authv1.ValidateTokenRequest{Token: ""})
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "service not ready")
		return
	}
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, "ready")
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var req AuthRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "неправильный JSON в запросе")
		return
	}

	resp, err := h.authClient.Register(r.Context(), &authv1.RegisterRequest{
		Email:    req.Email,
		Password: req.Password,
	})
	if err != nil {
		writeGRPCError(w, r.Context(), err)
		return
	}

	writeJSON(w, http.StatusCreated, AuthResponse{
		UserID: resp.GetUserId(),
		Email:  resp.GetEmail(),
		Token:  resp.GetToken(),
	})
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var req AuthRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "неправильный JSON в запросе")
		return
	}

	resp, err := h.authClient.Login(r.Context(), &authv1.LoginRequest{
		Email:    req.Email,
		Password: req.Password,
	})
	if err != nil {
		writeGRPCError(w, r.Context(), err)
		return
	}

	writeJSON(w, http.StatusOK, AuthResponse{
		UserID: resp.GetUserId(),
		Email:  resp.GetEmail(),
		Token:  resp.GetToken(),
	})
}

func (h *Handler) createTransaction(w http.ResponseWriter, r *http.Request) {
	var req CreateTransactionRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "неправильный JSON в запросе")
		return
	}

	created, err := h.ledgerClient.AddTransaction(r.Context(), toProtoTransactionRequest(req))
	if err != nil {
		writeGRPCError(w, r.Context(), err)
		return
	}

	writeJSON(w, http.StatusCreated, toTransactionResponse(created))
}

func parseWorkers(r *http.Request) (int, error) {
	raw := r.URL.Query().Get("workers")
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return 0, errors.New("параметр workers должен быть положительным числом")
	}
	return n, nil
}

func (h *Handler) bulkCreateTransactions(w http.ResponseWriter, r *http.Request) {
	workers, err := parseWorkers(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	var req []CreateTransactionRequest
	err = json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "неправильный JSON в запросе")
		return
	}

	protoTxs := make([]*ledgerv1.CreateTransactionRequest, 0, len(req))
	for _, item := range req {
		protoTxs = append(protoTxs, toProtoTransactionRequest(item))
	}

	res, err := h.ledgerClient.BulkImport(r.Context(), &ledgerv1.BulkImportRequest{
		Transactions: protoTxs,
		Workers:      int32(workers),
	})
	if err != nil {
		writeGRPCError(w, r.Context(), err)
		return
	}

	writeJSON(w, http.StatusOK, toBulkImportResponse(res))
}

func (h *Handler) importTransactionsCSV(w http.ResponseWriter, r *http.Request) {
	workers, err := parseWorkers(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	var src io.Reader = r.Body
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		file, _, err := r.FormFile("file")
		if err != nil {
			writeError(w, http.StatusBadRequest, "не удалось прочитать файл из поля file")
			return
		}
		defer file.Close()
		src = file
	}

	reader := csv.NewReader(src)
	reader.FieldsPerRecord = -1
	rows, err := reader.ReadAll()
	if err != nil {
		writeError(w, http.StatusBadRequest, "неправильный формат CSV")
		return
	}

	start := 0
	if len(rows) > 0 && len(rows[0]) > 0 {
		first := strings.ToLower(strings.TrimSpace(rows[0][0]))
		if first == "amount" || first == "сумма" {
			start = 1
		}
	}

	protoTxs := []*ledgerv1.CreateTransactionRequest{}
	indexMap := []int{}
	parseErrors := []BulkErrorResponse{}

	for i := start; i < len(rows); i++ {
		row := rows[i]
		rowIdx := i - start
		if len(row) < 4 {
			parseErrors = append(parseErrors, BulkErrorResponse{
				Index: rowIdx,
				Error: "ожидается 4 колонки: amount,category,description,date",
			})
			continue
		}

		amountStr := strings.ReplaceAll(strings.TrimSpace(row[0]), ",", ".")
		amount, err := strconv.ParseFloat(amountStr, 64)
		if err != nil {
			parseErrors = append(parseErrors, BulkErrorResponse{
				Index: rowIdx,
				Error: "сумма должна быть числом",
			})
			continue
		}

		protoTxs = append(protoTxs, &ledgerv1.CreateTransactionRequest{
			Amount:      amount,
			Category:    strings.TrimSpace(row[1]),
			Description: strings.TrimSpace(row[2]),
			Date:        strings.TrimSpace(row[3]),
		})
		indexMap = append(indexMap, rowIdx)
	}

	summary := BulkImportResponse{
		Rejected: len(parseErrors),
		Errors:   parseErrors,
	}

	if len(protoTxs) > 0 {
		res, err := h.ledgerClient.BulkImport(r.Context(), &ledgerv1.BulkImportRequest{
			Transactions: protoTxs,
			Workers:      int32(workers),
		})
		if err != nil {
			writeGRPCError(w, r.Context(), err)
			return
		}

		summary.Accepted = int(res.GetAccepted())
		summary.Rejected = summary.Rejected + int(res.GetRejected())
		for _, e := range res.GetErrors() {
			origIdx := int(e.GetIndex())
			if origIdx >= 0 && origIdx < len(indexMap) {
				origIdx = indexMap[origIdx]
			}
			summary.Errors = append(summary.Errors, BulkErrorResponse{
				Index: origIdx,
				Error: e.GetError(),
			})
		}
	}

	sort.Slice(summary.Errors, func(i, j int) bool {
		return summary.Errors[i].Index < summary.Errors[j].Index
	})

	writeJSON(w, http.StatusOK, summary)
}

func (h *Handler) exportTransactionsCSV(w http.ResponseWriter, r *http.Request) {
	resp, err := h.ledgerClient.ListTransactions(r.Context(), &emptypb.Empty{})
	if err != nil {
		writeGRPCError(w, r.Context(), err)
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="transactions.csv"`)
	w.WriteHeader(http.StatusOK)

	writer := csv.NewWriter(w)
	writer.Write([]string{"id", "amount", "category", "description", "date"})
	for _, tx := range resp.GetTransactions() {
		writer.Write([]string{
			strconv.FormatInt(tx.GetId(), 10),
			strconv.FormatFloat(tx.GetAmount(), 'f', 2, 64),
			tx.GetCategory(),
			tx.GetDescription(),
			tx.GetDate(),
		})
	}
	writer.Flush()
}

func (h *Handler) listTransactions(w http.ResponseWriter, r *http.Request) {
	resp, err := h.ledgerClient.ListTransactions(r.Context(), &emptypb.Empty{})
	if err != nil {
		writeGRPCError(w, r.Context(), err)
		return
	}

	result := []TransactionResponse{}
	for _, tx := range resp.GetTransactions() {
		result = append(result, toTransactionResponse(tx))
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) createBudget(w http.ResponseWriter, r *http.Request) {
	var req CreateBudgetRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "неправильный JSON в запросе")
		return
	}

	created, err := h.ledgerClient.SetBudget(r.Context(), &ledgerv1.CreateBudgetRequest{
		Category: req.Category,
		Limit:    req.Limit,
	})
	if err != nil {
		writeGRPCError(w, r.Context(), err)
		return
	}

	writeJSON(w, http.StatusCreated, toBudgetResponse(created))
}

func (h *Handler) listBudgets(w http.ResponseWriter, r *http.Request) {
	resp, err := h.ledgerClient.ListBudgets(r.Context(), &emptypb.Empty{})
	if err != nil {
		writeGRPCError(w, r.Context(), err)
		return
	}

	result := []BudgetResponse{}
	for _, b := range resp.GetBudgets() {
		result = append(result, toBudgetResponse(b))
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) reportSummary(w http.ResponseWriter, r *http.Request) {
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	fromTime, errFrom := time.Parse("2006-01-02", from)
	toTime, errTo := time.Parse("2006-01-02", to)
	if errFrom != nil || errTo != nil {
		writeError(w, http.StatusBadRequest, "нужны параметры from и to в формате YYYY-MM-DD")
		return
	}
	if fromTime.After(toTime) {
		writeError(w, http.StatusBadRequest, "дата from не может быть позже to")
		return
	}

	report, err := h.ledgerClient.GetReportSummary(r.Context(), &ledgerv1.ReportSummaryRequest{
		From: from,
		To:   to,
	})
	if err != nil {
		writeGRPCError(w, r.Context(), err)
		return
	}
	writeJSON(w, http.StatusOK, toReportResponse(report))
}

func ping(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, "pong")
}

func notFound(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotFound, "not found")
}
