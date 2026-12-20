package sqlite

import (
	"context"
	"fmt"
	"strings"

	"github.com/db-tech-uk/csync/mutex"
	"github.com/db-tech-uk/go-logger/logger"
	"github.com/db-tech-uk/go-nationalgrid"
	"github.com/db-tech-uk/go-progress/progress"

	"go-uk-maps-import/database/types"
)

type CreateTablesJob struct{}

func (j *CreateTablesJob) Setup(jobName string, input interface{}) (*progress.Job, error) {
	tasks := make([]*progress.Task, 0, len(types.MapLayers)*len(nationalgrid.NationalGridSquares))
	for _, layerType := range types.MapLayers.Ordered() {
		for square := range nationalgrid.NationalGridSquares {
			tasks = append(tasks, &progress.Task{
				ID:        fmt.Sprintf("%v_%v", layerType, square),
				Magnitude: 1,
			})
		}
	}

	job := progress.SetupJob(jobName, tasks)

	return job, nil
}

func (j *CreateTablesJob) Run(job *progress.Job, input interface{}) (interface{}, error) {
	e, ok := input.(SQLite)
	if !ok {
		return struct{}{}, fmt.Errorf("expected SQLite got %T", input)
	}

	for _, layerType := range types.MapLayers.Ordered() {
		fields := types.MapLayers[layerType]

		for square := range nationalgrid.NationalGridSquares {
			task, err := job.GetTask(fmt.Sprintf("%v_%v", layerType, square))
			if err != nil {
				return struct{}{}, err
			}
			task.Start()

			tableName := strings.ToLower(square)

			tableSQL, err := e.GetTableSQL(tableName, SQLiteTableParams, fields)
			if err != nil {
				return struct{}{}, err
			}

			logger.Log(
				logger.LVL_DEBUG,
				fmt.Sprintf("[%v] %+v\n", layerType, tableSQL),
			)

			numRows, err := createTable(e, layerType, tableName, tableSQL)
			if err != nil {
				return struct{}{}, err
			}

			logger.Log(
				logger.LVL_DEBUG,
				fmt.Sprintf("%v rows for table [%v.%v]\n", numRows, layerType, tableName),
			)

			task.End()
			job.UpdateBar()
		}
	}

	return struct{}{}, nil
}

// createTable runs tableSQL and returns the table's row count, holding the
// shared SQLite mutex for the duration.
func createTable(e SQLite, layerType, tableName, tableSQL string) (int, error) {
	mutex.Lock()
	defer mutex.Unlock()

	db := e.GetDB(layerType)

	if _, err := db.ExecContext(context.Background(), tableSQL); err != nil {
		return 0, fmt.Errorf("creating table %v.%v: %w", layerType, tableName, err)
	}

	var numRows int
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM %v", tableName)
	if err := db.QueryRowContext(context.Background(), countQuery).Scan(&numRows); err != nil {
		return 0, fmt.Errorf("counting rows in %v.%v: %w", layerType, tableName, err)
	}

	return numRows, nil
}
