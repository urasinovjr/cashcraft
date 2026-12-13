package domain

import "errors"

type Budget struct {
	Category string  `json:"category"`
	Limit    float64 `json:"limit"`
}

func (b Budget) Validate() error {
	if b.Limit <= 0 {
		return errors.New("лимит бюджета должен быть больше нуля")
	}
	if b.Category == "" {
		return errors.New("у бюджета не указана категория")
	}
	return nil
}
