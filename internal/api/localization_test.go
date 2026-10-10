package api

import (
	"bytes"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"mime/multipart"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestLocalizationJSON(t *testing.T) {
	rows := [][]string{{"key", "en", "zh-CN"}, {"common.save", "Save, please\nnow", "保存"}, {"common.code", "0012", ""}, {"__proto__.value", "safe", "安全"}}
	for _, nested := range []bool{true, false} {
		result, err := localizationJSON(rows, nested)
		if err != nil {
			t.Fatal(err)
		}
		var en map[string]any
		if err := json.Unmarshal([]byte(result["en"]), &en); err != nil {
			t.Fatal(err)
		}
		if nested {
			if en["common"].(map[string]any)["code"] != "0012" {
				t.Fatal(en)
			}
		} else if en["common.save"] != "Save, please\nnow" {
			t.Fatal(en)
		}
	}
}

func TestLocalizationInvalidRows(t *testing.T) {
	cases := [][][]string{
		{}, {{"key"}}, {{"name", "en"}}, {{"key", "en", "en"}}, {{"key", ""}},
		{{"key", "en"}, {"x", "1"}, {"x", "2"}},
		{{"key", "en"}, {"a", "1"}, {"a.b", "2"}},
		{{"key", "en"}, {"a.b", "1"}, {"a", "2"}},
		{{"key", "en"}, {"a..b", "1"}}, {{"key", "en"}, {"", "1"}},
		{{"key", "en"}, {"x", "1", "extra"}},
	}
	for _, rows := range cases {
		if _, err := localizationJSON(rows, true); err == nil {
			t.Fatalf("accepted %#v", rows)
		}
	}
}

func TestLocalizationRoundTrip(t *testing.T) {
	gin.SetMode(gin.TestMode)
	a := &API{}
	router := gin.New()
	router.POST("/export", a.exportLocalization)
	router.POST("/import", a.importLocalization)
	values := map[string]map[string]string{"en": {"common.save": "Save, \"please\"\nnow", "code": "0012", "formula": "=SUM(A1:A2)"}, "zh-CN": {"common.save": "保存", "code": "零零一二"}}
	for _, format := range []string{"csv", "xlsx"} {
		payload, _ := json.Marshal(languageTable{Languages: []string{"en", "zh-CN"}, Values: values, Format: format})
		request := httptest.NewRequest("POST", "/export", bytes.NewReader(payload))
		request.Header.Set("Content-Type", "application/json")
		exported := httptest.NewRecorder()
		router.ServeHTTP(exported, request)
		if exported.Code != 200 {
			t.Fatal(exported.Body.String())
		}
		if format == "csv" && !strings.HasPrefix(exported.Body.String(), "\ufeffkey,en,zh-CN") {
			t.Fatal("missing CSV header/BOM")
		}
		var upload bytes.Buffer
		writer := multipart.NewWriter(&upload)
		file, err := writer.CreateFormFile("file", "translations."+format)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = file.Write(exported.Body.Bytes())
		_ = writer.WriteField("mode", "flat")
		_ = writer.Close()
		request = httptest.NewRequest("POST", "/import", &upload)
		request.Header.Set("Content-Type", writer.FormDataContentType())
		imported := httptest.NewRecorder()
		router.ServeHTTP(imported, request)
		if imported.Code != 200 {
			t.Fatal(imported.Body.String())
		}
		var response struct {
			Languages map[string]string `json:"languages"`
		}
		if err := json.Unmarshal(imported.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		for language, expected := range values {
			var actual map[string]string
			if err := json.Unmarshal([]byte(response.Languages[language]), &actual); err != nil {
				t.Fatal(err)
			}
			for key := range values["en"] {
				if _, ok := expected[key]; !ok {
					expected[key] = ""
				}
			}
			if !reflect.DeepEqual(actual, expected) {
				t.Fatalf("%s %s: %#v != %#v", format, language, actual, expected)
			}
		}
	}
}
