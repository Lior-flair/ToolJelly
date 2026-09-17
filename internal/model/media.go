package model

import "time"

// MediaTask keeps the result available after leaving the transcription page.
type MediaTask struct {
	ID                uint      `json:"id" gorm:"primaryKey"`
	Filename          string    `json:"filename"`
	Size              int64     `json:"size"`
	Language          string    `json:"language"`
	Model             string    `json:"model"`
	Status            string    `json:"status" gorm:"index"`
	Progress          int       `json:"progress"`
	Duration          float64   `json:"duration"`
	RecognizedSeconds float64   `json:"recognizedSeconds"`
	Text              string    `json:"text"`
	Error             string    `json:"error"`
	CreatedAt         time.Time `json:"createdAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
}
