package model

import "time"

type Workspace struct {
	ID        uint `json:"-"`
	ProjectID uint `json:"projectId"`
	Collapsed bool `json:"collapsed"`
}

type AnalysisProject struct {
	Profiles          map[string]BuildProfile `gorm:"serializer:json" json:"profiles"`
	LastUsed          *time.Time              `json:"lastUsed"`
	Root              string                  `gorm:"uniqueIndex:idx_project_root,where:root <> '',collate:nocase" json:"root"`
	Kind              string                  `json:"kind"`
	Frontend          string                  `json:"frontend"`
	Description       string                  `json:"description"`
	Valid             bool                    `gorm:"-" json:"valid"`
	MenuSource        string                  `gorm:"type:text" json:"-"`
	MenuJSON          string                  `gorm:"type:text" json:"-"`
	ID                uint                    `gorm:"primaryKey" json:"id"`
	Name              string                  `gorm:"not null" json:"name"`
	Key               string                  `gorm:"not null;uniqueIndex" json:"key"`
	Stack             string                  `gorm:"not null;default:vue" json:"stack"`
	ScanConfigJSON    string                  `gorm:"type:text" json:"scanConfig"`
	AllowedHostsJSON  string                  `gorm:"type:text" json:"allowedHosts"`
	DefaultTemplateID *uint                   `json:"defaultTemplateId"`
	LastScannedAt     *time.Time              `json:"lastScannedAt"`
	CreatedAt         time.Time               `json:"createdAt"`
	UpdatedAt         time.Time               `json:"updatedAt"`
}

type RouteParseTemplate struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	ProjectID  *uint     `gorm:"index" json:"projectId"`
	Name       string    `gorm:"not null" json:"name"`
	Scene      string    `gorm:"not null" json:"scene"`
	ConfigJSON string    `gorm:"type:text;not null" json:"config"`
	Version    int       `gorm:"not null;default:1" json:"version"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type RouteSnapshot struct {
	ID              uint      `gorm:"primaryKey" json:"id"`
	ProjectID       uint      `gorm:"not null;index" json:"projectId"`
	TemplateID      uint      `gorm:"not null;index" json:"templateId"`
	SourceType      string    `gorm:"not null" json:"sourceType"`
	Scope           string    `gorm:"not null;default:role_scoped" json:"scope"`
	RoleLabel       string    `json:"roleLabel"`
	RolesJSON       string    `gorm:"type:text" json:"roles"`
	ContentSHA      string    `gorm:"size:64;not null" json:"contentSha"`
	RouteCount      int       `json:"routeCount"`
	PermissionCount int       `json:"permissionCount"`
	IsCurrent       bool      `gorm:"not null;default:false;index" json:"isCurrent"`
	CreatedAt       time.Time `json:"createdAt"`
}

type ImportedRoute struct {
	ID                uint   `gorm:"primaryKey" json:"id"`
	SnapshotID        uint   `gorm:"not null;index" json:"snapshotId"`
	ExternalID        string `gorm:"index" json:"externalId"`
	ParentExternalID  string `json:"parentExternalId"`
	Name              string `json:"name"`
	Path              string `gorm:"index" json:"path"`
	ComponentKey      string `gorm:"index" json:"componentKey"`
	Enabled           bool   `gorm:"not null;default:true" json:"enabled"`
	Redirect          string `json:"redirect"`
	ObservedRolesJSON string `gorm:"type:text" json:"observedRoles"`
}

type RoutePermission struct {
	ID                uint   `gorm:"primaryKey" json:"id"`
	SnapshotID        uint   `gorm:"not null;index" json:"snapshotId"`
	RouteID           *uint  `gorm:"index" json:"routeId"`
	Code              string `gorm:"not null;index" json:"code"`
	ObservedRolesJSON string `gorm:"type:text" json:"observedRoles"`
}

type PageRouteMapping struct {
	ID              uint      `gorm:"primaryKey" json:"id"`
	ProjectID       uint      `gorm:"not null;index" json:"projectId"`
	PageKey         string    `gorm:"not null;index" json:"pageKey"`
	RouteExternalID string    `gorm:"index" json:"routeExternalId"`
	RoutePath       string    `gorm:"index" json:"routePath"`
	Source          string    `gorm:"not null;default:manual" json:"source"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}
