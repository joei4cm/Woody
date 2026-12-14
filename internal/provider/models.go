package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"woody/internal/redact"
)

func ValidModel(id string) bool {
	return strings.TrimSpace(id) == id && id != "" && len(id) <= 256 && utf8.ValidString(id) && !strings.HasPrefix(id, "-") && !strings.ContainsAny(id, "\x00\r\n") && strings.IndexFunc(id, unicode.IsControl) < 0
}

// ListModels uses exactly the configured origin and never forwards credentials
// to redirects. Gateways without a list endpoint still allow manual IDs.
func ListModels(ctx context.Context, a ConfiguredAgent) ([]string, error) {
	r := a.Connection()
	a.ModelID = "list"
	if err := a.Ready(); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.Base+"/models", nil)
	if err != nil {
		return nil, errors.New("请检查接口地址")
	}
	authorize(req, r, os.Getenv(r.KeyEnv))
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New("无法连接到模型目录，请检查端点与网络")
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("模型目录返回 HTTP %d，可手填模型 ID", resp.StatusCode)
	}
	var result struct {
		Data   []struct{ ID string }
		Models []struct{ Name string }
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&result) != nil {
		return nil, errors.New("模型列表格式无法识别")
	}
	redactor := redact.Environment()
	var ids []string
	for _, row := range result.Data {
		if ValidModel(row.ID) && redactor.String(row.ID) == row.ID {
			ids = append(ids, row.ID)
		}
	}
	for _, row := range result.Models {
		if s := strings.TrimPrefix(row.Name, "models/"); ValidModel(s) && redactor.String(s) == s {
			ids = append(ids, s)
		}
	}
	if len(ids) == 0 {
		return nil, errors.New("未列出模型，可手动填写模型 ID")
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}
