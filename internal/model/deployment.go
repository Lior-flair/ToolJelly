package model

type BuildProfile struct {
	Manager string `json:"manager"`
	Install string `json:"install"`
	Script  string `json:"script"`
	Output  string `json:"output"`
	EnvFile string `json:"envFile"`
}

type SiteBinding struct {
	ServerID    uint   `gorm:"primaryKey;autoIncrement:false" json:"serverId"`
	Root        string `gorm:"primaryKey" json:"root"`
	Port        int    `gorm:"primaryKey;autoIncrement:false" json:"port"`
	ProjectID   uint   `gorm:"index" json:"projectId"`
	Environment string `json:"environment"`
}
