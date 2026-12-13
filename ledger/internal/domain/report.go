package domain

type BudgetUsage struct {
	Category string  `json:"category"`
	Spent    float64 `json:"spent"`
	Limit    float64 `json:"limit"`
	Percent  float64 `json:"percent"`
}

type ReportSummary struct {
	From        string             `json:"from"`
	To          string             `json:"to"`
	ByCategory  map[string]float64 `json:"by_category"`
	Total       float64            `json:"total"`
	BudgetUsage []BudgetUsage      `json:"budget_usage"`
}
