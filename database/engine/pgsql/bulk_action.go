package pgsql

import (
	"errors"
	"fmt"
	"sync"

	"github.com/db-tech-uk/go-logger/logger"
	"github.com/db-tech-uk/go-progress/progress"
)

// bulkAction runs sqlCommandTpl once per layer (formatted with the layer name)
// concurrently, and returns every failure joined into one error.
func bulkAction(job *progress.Job, input interface{}, sqlCommandTpl string) (interface{}, error) {
	e, ok := input.(PgSQL)
	if !ok {
		return struct{}{}, fmt.Errorf("expected PgSQL got %T", input)
	}

	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		errs []error
	)

	for layerType, task := range job.Tasks {
		task.Start()
		wg.Add(1)

		go func(task *progress.Task, lt string) {
			defer wg.Done()

			rawSQL := fmt.Sprintf(sqlCommandTpl, lt)

			logger.Log(
				logger.LVL_DEBUG,
				fmt.Sprintf("%+v\n", rawSQL),
			)

			if _, err := e.GetDB(lt).Exec(rawSQL); err != nil {
				mu.Lock()
				errs = append(errs, fmt.Errorf("%v: %w", rawSQL, err))
				mu.Unlock()
				return
			}

			task.End()
			job.UpdateBar()
		}(task, layerType)
	}

	wg.Wait()

	return struct{}{}, errors.Join(errs...)
}
