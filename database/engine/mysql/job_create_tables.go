package mysql

import (
	"fmt"
	"strings"

	"github.com/db-tech-uk/go-logger/logger"
	"github.com/db-tech-uk/go-nationalgrid"
	"github.com/db-tech-uk/go-progress/progress"

	"go-uk-maps-import/database/types"
)

type CreateTablesJob struct{}

func (j *CreateTablesJob) Setup(jobName string, input interface{}) (*progress.Job, error) {
	tasks := make([]*progress.Task, 0, len(types.MapLayers)*len(nationalgrid.NationalGridSquares))
	for layerType := range types.MapLayers {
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
	e, ok := input.(MySQL)
	if !ok {
		return struct{}{}, fmt.Errorf("expected MySQL got %T", input)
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
			fullTableName := e.GetTableName(fmt.Sprintf("%v.%v", layerType, tableName))

			tableSQL, err := e.GetTableSQL(fullTableName, MySQLTableParams, fields)
			if err != nil {
				return struct{}{}, err
			}

			logger.Log(
				logger.LVL_DEBUG,
				fmt.Sprintf("%+v\n", tableSQL),
			)

			if _, err := e.GetDB(layerType).Exec(tableSQL); err != nil {
				return struct{}{}, fmt.Errorf("creating table %v: %w", fullTableName, err)
			}

			task.End()
			job.UpdateBar()
		}
	}

	return struct{}{}, nil
}
