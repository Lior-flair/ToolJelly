package api

import (
	"bytes"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"zero-devops-shell/internal/model"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm/clause"
)

func (a *API) exportServers(c *gin.Context) {
	var servers []model.Server
	if err := a.DB.Find(&servers).Error; err != nil {
		fail(c, http.StatusInternalServerError, "could not export servers")
		return
	}
	book := excelize.NewFile()
	defer book.Close()
	sheet := "Servers"
	_ = book.SetSheetName("Sheet1", sheet)
	_ = book.SetSheetRow(sheet, "A1", &[]any{"Name", "Address", "Port", "Username", "EncryptedPassword"})
	for i, server := range servers {
		_ = book.SetSheetRow(sheet, fmt.Sprintf("A%d", i+2), &[]any{server.Name, server.IP, server.Port, server.Username, server.EncryptedPassword})
	}
	buffer := new(bytes.Buffer)
	if err := book.Write(buffer); err != nil {
		fail(c, http.StatusInternalServerError, "could not create workbook")
		return
	}
	c.Header("Content-Disposition", `attachment; filename="servers.xlsx"`)
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", buffer.Bytes())
}

func (a *API) importServers(c *gin.Context) {
	file, err := c.FormFile("file")
	if err != nil {
		fail(c, http.StatusBadRequest, "Excel file is required")
		return
	}
	source, err := file.Open()
	if err != nil {
		fail(c, http.StatusBadRequest, "cannot open upload")
		return
	}
	defer source.Close()
	book, err := excelize.OpenReader(source)
	if err != nil {
		fail(c, http.StatusBadRequest, "invalid Excel workbook")
		return
	}
	defer book.Close()
	rows, err := book.GetRows(book.GetSheetName(0))
	if err != nil {
		fail(c, http.StatusBadRequest, "cannot read workbook")
		return
	}
	imported, skipped := 0, 0
	hasName := len(rows) > 0 && len(rows[0]) >= 5 && strings.EqualFold(strings.TrimSpace(rows[0][0]), "Name")
	passwordColumn := 3
	if hasName {
		passwordColumn = 4
	}
	passwordEncrypted := len(rows) > 0 && len(rows[0]) > passwordColumn && strings.EqualFold(strings.TrimSpace(rows[0][passwordColumn]), "EncryptedPassword")
	for i, row := range rows {
		if i == 0 || len(row) <= passwordColumn {
			continue
		}
		offset := 0
		name := ""
		if hasName {
			name = strings.TrimSpace(row[0])
			offset = 1
		}
		port, portErr := strconv.Atoi(strings.TrimSpace(row[offset+1]))
		address, addressErr := normalizeServerAddress(row[offset])
		if addressErr != nil || portErr != nil || port < 1 || port > 65535 || row[offset+2] == "" || row[passwordColumn] == "" {
			skipped++
			continue
		}
		var encrypted string
		if passwordEncrypted {
			encrypted = strings.TrimSpace(row[passwordColumn])
			// Reject ciphertext from another installation or a damaged workbook.
			if _, err := a.Cipher.Decrypt(encrypted); err != nil {
				skipped++
				continue
			}
		} else {
			encrypted, err = a.Cipher.Encrypt(row[passwordColumn])
			if err != nil {
				skipped++
				continue
			}
		}
		server := model.Server{Name: name, IP: address, Port: port, Username: strings.TrimSpace(row[offset+2]), EncryptedPassword: encrypted}
		result := a.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&server)
		if result.Error != nil || result.RowsAffected == 0 {
			skipped++
		} else {
			imported++
		}
	}
	c.JSON(http.StatusOK, gin.H{"imported": imported, "skipped": skipped})
}
