package importer

import (
	"fmt"
	"time"

	"github.com/db-tech-uk/go-logger/logger"
	"github.com/db-tech-uk/go-utils/timeutils"

	"go-uk-maps-import/database"
	"go-uk-maps-import/database/engine"
	"go-uk-maps-import/database/engine/mysql"
	"go-uk-maps-import/database/engine/sqlite"
	"go-uk-maps-import/products"
	"go-uk-maps-import/rates"
	"go-uk-maps-import/sqlwriter"
)

func Run(start time.Time, config Config) error {
	funcName := "runner.Run"
	importStart := time.Now()

	if config.UseFiles {
		// Start SQL Writer
		sqlwriter.Start()
	}

	// Do the import: District from its shapefiles, then the other products
	var rateInfo []rates.RateInfo

	var err error

	// District is imported from the shapefiles given, as Run always has
	district := len(config.ShapeFiles) > 0

	if district {
		rateInfo, err = doImport(config)
		if err != nil {
			return fmt.Errorf("%v %v", funcName, err.Error())
		}
	}

	for _, p := range config.Products {
		info, err := ImportProduct(config, p, config.ProductFolders[p.ID])
		if err != nil {
			return fmt.Errorf("%v %v", funcName, err.Error())
		}

		logProduct(p, info)
	}

	switch se := config.DB.StorageEngine.(type) {
	case *mysql.MySQL:

		if config.UseFiles {
			// Stop SQL Writer
			sqlwriter.Stop()

			// SQL files that were generated
			sqlFiles, err := database.GetGeneratedSQLFiles(sqlwriter.Folder)
			if err != nil {
				return fmt.Errorf("%v %v", funcName, err.Error())
			}

			// Finish off the SQL files
			err = sqlwriter.FinishSQLFiles(sqlFiles)
			if err != nil {
				return fmt.Errorf("%v %v", funcName, err.Error())
			}

			// Checksums
			err = sqlwriter.CalculateChecksums(sqlFiles, config.ChecksumLog)
			if err != nil {
				return fmt.Errorf("%v %v", funcName, err.Error())
			}

			// Database Inserts
			if !config.SkipInserts {
				err = engine.DoInserts(config.DB.DBConfig, sqlFiles)
				if err != nil {
					return fmt.Errorf("%v %v", funcName, err.Error())
				}
			}
		}

	case *sqlite.SQLite:

		// Write sqlite in-memory databases to files
		err = se.InMemoryToFiles()
		if err != nil {
			return fmt.Errorf("%v %v", funcName, err.Error())
		}

		// Why? ¯\_(ツ)_/¯
		if config.UseFiles {
			// Export the SQLite databases to .sql files
			err = se.ExportToMySQLFiles()
			if err != nil {
				return fmt.Errorf("%v %v", funcName, err.Error())
			}

			// Stop SQL Writer
			sqlwriter.Stop()

			// Connect and prepare MySQL
			e := &mysql.MySQL{
				Config: mysql.MySQLConfig{
					Host:    *config.DB.DBConfig.Host,
					Port:    *config.DB.DBConfig.Port,
					User:    *config.DB.DBConfig.User,
					Pass:    *config.DB.DBConfig.Pass,
					Schema:  *config.DB.DBConfig.Schema,
					Timeout: *config.DB.DBConfig.Timeout,
				},
			}
			err := e.Connect()
			if err != nil {
				return fmt.Errorf("%v %v", funcName, err.Error())
			}
			err = e.Prepare()
			if err != nil {
				return fmt.Errorf("%v %v", funcName, err.Error())
			}

			if !config.SkipInserts {
				// SQL files that were generated
				sqlFiles, err := database.GetGeneratedSQLFiles(sqlwriter.Folder)
				if err != nil {
					return fmt.Errorf("%v %v", funcName, err.Error())
				}

				// Finish off the SQL files
				err = sqlwriter.FinishSQLFiles(sqlFiles)
				if err != nil {
					return fmt.Errorf("%v %v", funcName, err.Error())
				}

				// Checksums
				err = sqlwriter.CalculateChecksums(sqlFiles, config.ChecksumLog)
				if err != nil {
					return fmt.Errorf("%v %v", funcName, err.Error())
				}

				// Database Inserts
				if !config.SkipInserts {
					// Insert Into MySQL
					err = engine.DoInserts(config.DB.DBConfig, sqlFiles)
					if err != nil {
						return fmt.Errorf("%v %v", funcName, err.Error())
					}
				}
			}
		}
	}

	if !district {
		logger.Log(logger.LVL_APP, fmt.Sprintf("Import took %v", timeutils.Took(importStart)))

		return nil
	}

	// Count the number of records processed
	rates.LogRecordsProcessed(config.TimingsLog, rateInfo)

	// Count the number of rows generated
	rates.LogRowsGenerated(config.TimingsLog, rateInfo)

	// Run Row Counts Checks
	database.LogRowCountChecks(config.DB.StorageEngine, config.DataFolder, rateInfo)

	// Calculate and log average rate
	rates.LogAvgRate(config.TimingsLog, rateInfo)

	// Calculate and log maximum rate
	rates.LogMaxRate(config.TimingsLog, rateInfo)

	// Calculate and log actual rate
	duration := time.Since(importStart)
	rates.LogActualRate(config.TimingsLog, rateInfo, duration)

	// Log import time
	took := timeutils.Took(importStart)
	logger.Log(
		logger.LVL_APP,
		fmt.Sprintf("Import took %v", took),
	)

	return nil
}

// logProduct logs a product's records read and rows stored.
func logProduct(p products.Product, info []rates.RateInfo) {
	records, rows := 0, 0

	for _, ri := range info {
		records += ri.Records
		for _, n := range ri.Rows {
			rows += n
		}
	}

	logger.Log(logger.LVL_APP, fmt.Sprintf("Imported %v: %d layers, %d records as %d rows", p.Name, len(info), records, rows))
}
