package db

import (
	"zero-devops-shell/internal/model"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func Open(path string) (*gorm.DB, error) {
	database, err := gorm.Open(sqlite.Open(path), &gorm.Config{Logger: logger.Default.LogMode(logger.Warn)})
	if err != nil {
		return nil, err
	}
	if err := database.AutoMigrate(
		&model.Server{}, &model.NginxService{}, &model.AdminCredential{},
		&model.AnalysisProject{}, &model.RouteParseTemplate{}, &model.RouteSnapshot{},
		&model.ImportedRoute{}, &model.RoutePermission{}, &model.PageRouteMapping{},
		&model.AnalysisScan{}, &model.AnalysisCodeUnit{}, &model.AnalysisEndpoint{}, &model.AnalysisUsage{},
		&model.AnalysisLocalRoute{}, &model.AnalysisCondition{},
		&model.AnalysisDependency{}, &model.AnalysisPageRouteLink{},
	); err != nil {
		return nil, err
	}
	return database, nil
}
