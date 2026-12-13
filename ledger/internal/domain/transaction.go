package domain

import "errors"

var ErrBudgetExceeded = errors.New("budget exceeded")

type Transaction struct {
	ID          int
	Amount      float64
	Category    string
	Description string
	Date        string
}

func (t Transaction) Validate() error {
	if t.Amount == 0 {
		return errors.New("сумма транзакции не может быть нулевой")
	}
	if t.Amount < 0 {
		return errors.New("сумма транзакции не может быть отрицательной")
	}
	if t.Category == "" {
		return errors.New("у транзакции не указана категория")
	}
	if t.Date == "" {
		return errors.New("у транзакции не указана дата")
	}
	return nil
}
