package model

import "time"

type AnalysisScan struct {
	MenuHints     string     `gorm:"type:text" json:"-"`
	LookupJSON    string     `gorm:"type:text" json:"-"`
	ID            uint       `gorm:"primaryKey" json:"id"`
	ProjectID     uint       `gorm:"not null;index" json:"projectId"`
	Status        string     `gorm:"not null;index" json:"status"`
	FileCount     int        `json:"fileCount"`
	PageCount     int        `json:"pageCount"`
	EndpointCount int        `json:"endpointCount"`
	UsageCount    int        `json:"usageCount"`
	WarningCount  int        `json:"warningCount"`
	ErrorMessage  string     `gorm:"size:1000" json:"errorMessage,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
	CompletedAt   *time.Time `json:"completedAt,omitempty"`
}

type AnalysisCodeUnit struct {
	ID          uint   `gorm:"primaryKey" json:"id"`
	ScanID      uint   `gorm:"not null;index" json:"scanId"`
	ProjectID   uint   `gorm:"not null;index" json:"projectId"`
	Path        string `gorm:"size:1000;not null;index" json:"path"`
	Kind        string `gorm:"size:32;not null;index" json:"kind"`
	ImportsJSON string `gorm:"type:text" json:"imports"`
}

type AnalysisEndpoint struct {
	ID        uint   `gorm:"primaryKey" json:"id"`
	ScanID    uint   `gorm:"not null;index" json:"scanId"`
	ProjectID uint   `gorm:"not null;index" json:"projectId"`
	Method    string `gorm:"size:16;not null;index" json:"method"`
	Path      string `gorm:"size:500;not null;index" json:"path"`
	Dynamic   bool   `gorm:"not null;default:false" json:"dynamic"`
}

type AnalysisUsage struct {
	ID         uint    `gorm:"primaryKey" json:"id"`
	ScanID     uint    `gorm:"not null;index" json:"scanId"`
	ProjectID  uint    `gorm:"not null;index" json:"projectId"`
	EndpointID uint    `gorm:"not null;index" json:"endpointId"`
	UnitID     uint    `gorm:"not null;index" json:"unitId"`
	File       string  `gorm:"size:1000;not null;index" json:"file"`
	Line       int     `json:"line"`
	Status     string  `gorm:"size:32;not null;index" json:"status"`
	Evidence   string  `gorm:"size:64;not null" json:"evidence"`
	Expression string  `gorm:"size:1000" json:"expression"`
	Confidence float64 `json:"confidence"`
}

type AnalysisLocalRoute struct {
	ID           uint   `gorm:"primaryKey" json:"id"`
	ScanID       uint   `gorm:"not null;index" json:"scanId"`
	ProjectID    uint   `gorm:"not null;index" json:"projectId"`
	File         string `gorm:"size:1000;not null" json:"file"`
	Line         int    `json:"line"`
	Path         string `gorm:"size:500;not null;index" json:"path"`
	Name         string `gorm:"size:300" json:"name"`
	ComponentKey string `gorm:"size:1000;index" json:"componentKey"`
	Status       string `gorm:"size:32;not null;index" json:"status"`
}

type AnalysisCondition struct {
	ID        uint   `gorm:"primaryKey" json:"id"`
	ScanID    uint   `gorm:"not null;index" json:"scanId"`
	ProjectID uint   `gorm:"not null;index" json:"projectId"`
	File      string `gorm:"size:1000;not null;index" json:"file"`
	Line      int    `json:"line"`
	Kind      string `gorm:"size:32;not null;index" json:"kind"`
	Value     string `gorm:"size:300;not null;index" json:"value"`
	Status    string `gorm:"size:32;not null;index" json:"status"`
}

type AnalysisDependency struct {
	ID         uint   `gorm:"primaryKey" json:"id"`
	ScanID     uint   `gorm:"not null;index" json:"scanId"`
	ProjectID  uint   `gorm:"not null;index" json:"projectId"`
	FromUnitID uint   `gorm:"not null;index" json:"fromUnitId"`
	ToPath     string `gorm:"size:1000;not null;index" json:"toPath"`
	Status     string `gorm:"size:32;not null;index" json:"status"`
	Evidence   string `gorm:"size:64;not null" json:"evidence"`
}

type AnalysisPageRouteLink struct {
	ID         uint    `gorm:"primaryKey" json:"id"`
	ProjectID  uint    `gorm:"not null;index" json:"projectId"`
	ScanID     uint    `gorm:"not null;index" json:"scanId"`
	RouteID    uint    `gorm:"not null;index" json:"routeId"`
	UnitID     uint    `gorm:"not null;index" json:"unitId"`
	Source     string  `gorm:"size:32;not null;index" json:"source"`
	Confidence float64 `json:"confidence"`
}
