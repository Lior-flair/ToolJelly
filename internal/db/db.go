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
		&model.Activity{}, &model.Release{}, &model.SiteBinding{}, &model.Workspace{}, &model.Server{}, &model.NginxService{},
		&model.MediaTask{},
		&model.AnalysisProject{}, &model.RouteParseTemplate{}, &model.RouteSnapshot{},
		&model.ImportedRoute{}, &model.RoutePermission{}, &model.PageRouteMapping{},
		&model.AnalysisScan{}, &model.AnalysisCodeUnit{}, &model.AnalysisEndpoint{}, &model.AnalysisUsage{},
		&model.AnalysisLocalRoute{}, &model.AnalysisCondition{},
		&model.AnalysisDependency{}, &model.AnalysisPageRouteLink{},
	); err != nil {
		return nil, err
	}
	if err := database.Model(&model.Release{}).Where("status = ?", "running").Update("status", "interrupted").Error; err != nil {
		return nil, err
	}
	if err := database.Model(&model.MediaTask{}).Where("status IN ?", []string{"preparing", "recognizing"}).Updates(map[string]any{
		"status": "error", "error": "程序已重启，上次提取中断。请重新选择文件开始提取。",
	}).Error; err != nil {
		return nil, err
	}
	return database, nil
}
