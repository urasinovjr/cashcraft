package service

import (
	"context"
	"ledger/internal/domain"
	"sort"
	"sync"
	"sync/atomic"
)

const DefaultBulkWorkers = 4

type bulkJob struct {
	index int
	tx    domain.Transaction
}

type bulkItemResult struct {
	index int
	err   error
}

func (s *LedgerService) BulkImport(ctx context.Context, txs []domain.Transaction, workers int) (domain.BulkResult, error) {
	if workers <= 0 {
		workers = DefaultBulkWorkers
	}

	jobs := make(chan bulkJob)
	results := make(chan bulkItemResult)

	var accepted int64
	var rejected int64
	errs := []domain.BulkError{}

	collectorDone := make(chan struct{})
	go func() {
		defer close(collectorDone)
		for res := range results {
			if res.err != nil {
				atomic.AddInt64(&rejected, 1)
				errs = append(errs, domain.BulkError{
					Index: res.index,
					Error: res.err.Error(),
				})
			} else {
				atomic.AddInt64(&accepted, 1)
			}
		}
	}()

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				select {
				case <-ctx.Done():
					return
				default:
				}

				_, err := s.AddTransaction(ctx, job.tx)
				if ctx.Err() != nil {
					return
				}

				select {
				case results <- bulkItemResult{index: job.index, err: err}:
				case <-ctx.Done():
					return
				}
			}
		}()
	}

	producerDone := make(chan struct{})
	go func() {
		defer close(producerDone)
		defer close(jobs)
		for i, tx := range txs {
			select {
			case jobs <- bulkJob{index: i, tx: tx}:
			case <-ctx.Done():
				return
			}
		}
	}()

	wg.Wait()
	close(results)
	<-collectorDone
	<-producerDone

	sort.Slice(errs, func(i, j int) bool {
		return errs[i].Index < errs[j].Index
	})

	summary := domain.BulkResult{
		Accepted: int(atomic.LoadInt64(&accepted)),
		Rejected: int(atomic.LoadInt64(&rejected)),
		Errors:   errs,
	}

	if ctx.Err() != nil {
		return summary, ctx.Err()
	}
	return summary, nil
}
