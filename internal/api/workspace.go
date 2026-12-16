package api

import (
	"time"

	"zero-devops-shell/internal/model"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func (a *API) workspace(c *gin.Context) {
	var state model.Workspace
	state.ID = 1
	var patch struct {
		ProjectID *uint `json:"projectId"`
		Collapsed *bool `json:"collapsed"`
	}
	if c.Request.Method == "PUT" && c.ShouldBindJSON(&patch) != nil {
		fail(c, 400, "invalid workspace")
		return
	}
	err := a.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.FirstOrCreate(&state).Error; err != nil {
			return err
		}
		if patch.Collapsed != nil {
			state.Collapsed = *patch.Collapsed
		}
		if patch.ProjectID != nil {
			state.ProjectID = *patch.ProjectID
			if state.ProjectID != 0 {
				result := tx.Model(&model.AnalysisProject{}).Where("id = ?", state.ProjectID).UpdateColumn("last_used", time.Now())
				if result.Error != nil {
					return result.Error
				}
				if result.RowsAffected != 1 {
					return gorm.ErrRecordNotFound
				}
			}
		}
		if c.Request.Method == "PUT" {
			return tx.Save(&state).Error
		}
		return nil
	})
	if err != nil {
		fail(c, 409, "could not update workspace")
		return
	}
	c.JSON(200, state)
}
