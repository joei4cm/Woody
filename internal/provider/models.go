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
	ids, _, err := DiscoverModels(ctx, a)
	return ids, err
}

// DiscoverModels retains optional window sizes published alongside model IDs.
func DiscoverModels(ctx context.Context, a ConfiguredAgent) ([]string, map[string]int, error) {
	r := a.Connection()
	a.ModelID = "list"
	if err := a.Ready(); err != nil {
		return nil, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.Base+"/models", nil)
	if err != nil {
		return nil, nil, errors.New("请检查接口地址")
	}
	authorize(req, r, os.Getenv(r.KeyEnv))
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, errors.New("无法连接到模型目录，请检查端点与网络")
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return nil, nil, fmt.Errorf("模型目录返回 HTTP %d，可手填模型 ID", resp.StatusCode)
	}
	var result struct {
		Data []struct {
			ID     string
			Length int `json:"context_length"`
			Window int `json:"context_window"`
			Max    int `json:"max_context_length"`
		}
		Models []struct {
			Name string
		}
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&result) != nil {
		return nil, nil, errors.New("模型列表格式无法识别")
	}
	redactor := redact.Environment()
	var ids []string
	limits := map[string]int{}
	for _, row := range result.Data {
		if ValidModel(row.ID) && redactor.String(row.ID) == row.ID {
			ids = append(ids, row.ID)
			for _, size := range []int{row.Length, row.Window, row.Max} {
				if size > 0 {
					limits[row.ID] = size
					break
				}
			}
		}
	}
	for _, row := range result.Models {
		if s := strings.TrimPrefix(row.Name, "models/"); ValidModel(s) && redactor.String(s) == s {
			ids = append(ids, s)
		}
	}
	if len(ids) == 0 {
		return nil, nil, errors.New("未列出模型，可手动填写模型 ID")
	}
	slices.Sort(ids)
	return slices.Compact(ids), limits, nil
}
