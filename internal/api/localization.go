package api

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
	"io"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
)

const localizationLimit = 32 << 20

type languageTable struct {
	Languages []string                     `json:"languages"`
	Values    map[string]map[string]string `json:"values"`
	Format    string                       `json:"format"`
}

func (a *API) exportLocalization(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, localizationLimit)
	var input languageTable
	if err := c.ShouldBindJSON(&input); err != nil || len(input.Languages) == 0 {
		fail(c, 400, "请选择语言，并检查数据大小（最多 32 MB）")
		return
	}
	if input.Format != "csv" && input.Format != "xlsx" {
		fail(c, 400, "请选择 Excel 或 CSV")
		return
	}
	seen, keys := map[string]bool{}, map[string]bool{}
	for _, language := range input.Languages {
		if strings.TrimSpace(language) == "" || language == "key" || seen[language] {
			fail(c, 400, "语言名称为空、重复或与 key 冲突")
			return
		}
		seen[language] = true
		for key := range input.Values[language] {
			keys[key] = true
		}
	}
	ordered := make([]string, 0, len(keys))
	for key := range keys {
		ordered = append(ordered, key)
	}
	sort.Strings(ordered)
	rows := [][]string{append([]string{"key"}, input.Languages...)}
	for _, key := range ordered {
		row := []string{key}
		for _, language := range input.Languages {
			row = append(row, input.Values[language][key])
		}
		rows = append(rows, row)
	}
	var buffer bytes.Buffer
	if input.Format == "csv" {
		buffer.WriteString("\xef\xbb\xbf")
		writer := csv.NewWriter(&buffer)
		if err := writer.WriteAll(rows); err != nil {
			fail(c, 500, err.Error())
			return
		}
		c.Header("Content-Disposition", `attachment; filename="translations.csv"`)
		c.Data(200, "text/csv; charset=utf-8", buffer.Bytes())
		return
	}
	book := excelize.NewFile()
	defer book.Close()
	if len(rows) > 1048576 || len(rows[0]) > 16384 {
		fail(c, 400, "数据超过 Excel 行列限制")
		return
	}
	for i, row := range rows {
		for j, value := range row {
			if len([]rune(value)) > 32767 {
				fail(c, 400, fmt.Sprintf("第 %d 行超过 Excel 单元格长度限制", i+1))
				return
			}
			cell, _ := excelize.CoordinatesToCellName(j+1, i+1)
			if err := book.SetCellStr("Sheet1", cell, value); err != nil {
				fail(c, 500, err.Error())
				return
			}
		}
	}
	_ = book.SetColWidth("Sheet1", "A", "A", 42)
	last, _ := excelize.ColumnNumberToName(len(rows[0]))
	_ = book.SetColWidth("Sheet1", "B", last, 36)
	if err := book.Write(&buffer); err != nil {
		fail(c, 500, err.Error())
		return
	}
	c.Header("Content-Disposition", `attachment; filename="translations.xlsx"`)
	c.Data(200, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", buffer.Bytes())
}

func localizationJSON(rows [][]string, nested bool) (map[string]string, error) {
	if len(rows) == 0 || len(rows[0]) < 2 || strings.TrimSpace(strings.TrimPrefix(rows[0][0], "\ufeff")) != "key" {
		return nil, fmt.Errorf("表头必须为 key,en,...，至少包含一种语言")
	}
	languages := make([]string, len(rows[0])-1)
	objects := map[string]map[string]any{}
	for i, header := range rows[0][1:] {
		name := strings.TrimSpace(header)
		if name == "" || name == "key" || objects[name] != nil {
			return nil, fmt.Errorf("语言表头为空、重复或与 key 冲突")
		}
		languages[i] = name
		objects[name] = map[string]any{}
	}
	seen := map[string]bool{}
	for i, row := range rows[1:] {
		blank := true
		for _, cell := range row {
			if cell != "" {
				blank = false
			}
		}
		if blank {
			continue
		}
		if len(row) > len(rows[0]) {
			return nil, fmt.Errorf("第 %d 行列数超过表头", i+2)
		}
		key := row[0]
		if strings.TrimSpace(key) == "" || seen[key] {
			return nil, fmt.Errorf("第 %d 行 key 为空或重复：%s", i+2, key)
		}
		seen[key] = true
		parts := []string{key}
		if nested {
			parts = strings.Split(key, ".")
		}
		for _, part := range parts {
			if part == "" {
				return nil, fmt.Errorf("第 %d 行 key 包含空路径", i+2)
			}
		}
		for j, language := range languages {
			target := objects[language]
			for _, part := range parts[:len(parts)-1] {
				if existing, ok := target[part]; ok {
					child, ok := existing.(map[string]any)
					if !ok {
						return nil, fmt.Errorf("key 路径冲突：%s", key)
					}
					target = child
				} else {
					child := map[string]any{}
					target[part] = child
					target = child
				}
			}
			last := parts[len(parts)-1]
			if _, exists := target[last]; exists {
				return nil, fmt.Errorf("key 路径冲突：%s", key)
			}
			value := ""
			if j+1 < len(row) {
				value = row[j+1]
			}
			target[last] = value
		}
	}
	result := map[string]string{}
	for language, object := range objects {
		content, err := json.MarshalIndent(object, "", "  ")
		if err != nil {
			return nil, err
		}
		result[language] = string(content)
	}
	return result, nil
}

func (a *API) importLocalization(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, localizationLimit)
	file, err := c.FormFile("file")
	if err != nil {
		fail(c, 400, "请选择 Excel / CSV 文件（最多 32 MB）")
		return
	}
	defer c.Request.MultipartForm.RemoveAll()
	mode := c.PostForm("mode")
	if mode != "nested" && mode != "flat" {
		fail(c, 400, "请选择嵌套或平铺 key")
		return
	}
	source, err := file.Open()
	if err != nil {
		fail(c, 400, "无法读取文件")
		return
	}
	defer source.Close()
	var rows [][]string
	switch strings.ToLower(filepath.Ext(file.Filename)) {
	case ".csv":
		data, readErr := io.ReadAll(source)
		if readErr != nil {
			fail(c, 400, "无法读取 CSV")
			return
		}
		reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(data), "\ufeff")))
		reader.FieldsPerRecord = -1
		rows, err = reader.ReadAll()
	case ".xlsx", ".xlsm":
		var book *excelize.File
		book, err = excelize.OpenReader(source, excelize.Options{UnzipSizeLimit: 64 << 20, UnzipXMLSizeLimit: 16 << 20})
		if err == nil {
			defer book.Close()
			rows, err = book.GetRows(book.GetSheetName(0), excelize.Options{RawCellValue: true})
		}
	default:
		fail(c, 400, "仅支持 .xlsx、.xlsm、.csv 文件")
		return
	}
	if err != nil {
		fail(c, 400, "文件解析失败："+err.Error())
		return
	}
	result, err := localizationJSON(rows, mode == "nested")
	if err != nil {
		fail(c, 400, err.Error())
		return
	}
	c.JSON(200, gin.H{"languages": result})
}
