package model

import "time"

type Server struct {
	ID                uint      `gorm:"primaryKey" json:"id"`
	Name              string    `json:"name"`
	IP                string    `gorm:"not null;index:idx_server_endpoint,unique" json:"ip"`
	Port              int       `gorm:"not null;index:idx_server_endpoint,unique" json:"port"`
	Username          string    `gorm:"not null" json:"username"`
	EncryptedPassword string    `gorm:"not null" json:"-"`
	CreatedAt         time.Time `json:"createdAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

type ServerView struct {
	ID        uint      `json:"id"`
	Name      string    `json:"name"`
	IP        string    `json:"ip"`
	Port      int       `json:"port"`
	Username  string    `json:"username"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type NginxService struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	ServerID   uint      `gorm:"not null;index:idx_nginx_source,unique" json:"serverId"`
	File       string    `gorm:"not null;index:idx_nginx_source,unique" json:"file"`
	BlockIndex int       `gorm:"not null;index:idx_nginx_source,unique" json:"index"`
	ListenPort int       `json:"listenPort"`
	RootPath   string    `json:"rootPath"`
	HasProxy   bool      `json:"hasProxy"`
	Raw        string    `gorm:"type:text" json:"raw"`
	ContentSHA string    `gorm:"size:64;not null" json:"contentSha"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type AdminCredential struct {
	ID           uint   `gorm:"primaryKey"`
	PasswordHash string `gorm:"not null"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

func (s Server) View() ServerView {
	return ServerView{ID: s.ID, Name: s.Name, IP: s.IP, Port: s.Port, Username: s.Username, CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt}
}
