package model

import "time"

type Activity struct {
	ID        uint      `json:"id"`
	Page      string    `json:"page"`
	Action    string    `json:"action"`
	Kind      string    `json:"kind"`
	Status    int       `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

type Release struct {
	Runtime        string    `json:"runtime"`
	Image          string    `json:"image"`
	ImageID        string    `json:"imageId"`
	PreviousImage  string    `json:"previousImage"`
	ComposeFile    string    `json:"composeFile"`
	ComposeProject string    `json:"composeProject"`
	NginxContainer string    `json:"nginxContainer"`
	HostRoot       string    `json:"-"`
	ID             uint      `json:"id"`
	ServerID       uint      `json:"serverId" gorm:"index"`
	Host           string    `json:"host"`
	ProjectID      uint      `json:"projectId"`
	Environment    string    `json:"environment"`
	Kind           string    `json:"kind"`
	Root           string    `json:"root"`
	Port           int       `json:"port"`
	Unit           string    `json:"unit"`
	HealthURL      string    `json:"healthUrl"`
	HealthSeconds  int       `json:"healthSeconds"`
	Recovery       string    `json:"recovery"`
	Status         string    `json:"status"`
	Snapshot       string    `json:"-"`
	Restorable     bool      `gorm:"-" json:"restorable"`
	CreatedAt      time.Time `json:"createdAt"`
}
