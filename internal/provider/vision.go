package provider

import (
	"context"
	"encoding/base64"
	"errors"
)

// Vision uses one explicit API route. Never relay a window to fallback
// providers, a command-line adapter, or a coding tool.
func Vision(ctx context.Context, a ConfiguredAgent, system, user string, jpeg []byte) (CallResult, error) {
	if len(jpeg) == 0 || len(jpeg) > 4<<20 || a.ExecKind == "cli" || a.Connection().Engine != "" {
		return CallResult{}, errors.New("请检查接入设置")
	}
	return generate(ctx, a, system, user, false, nil, false, jpeg)
}

func attachJPEG(payload obj, protocol string, native bool, user string, b []byte) {
	data := base64.StdEncoding.EncodeToString(b)
	uri := "data:image/jpeg;base64," + data
	switch {
	case native:
		payload["messages"].([]obj)[1]["images"] = []string{data}
	case protocol == Messages:
		payload["messages"].([]obj)[0]["content"] = []obj{{"type": "image", "source": obj{"type": "base64", "media_type": "image/jpeg", "data": data}}, {"type": "text", "text": user}}
	case protocol == Gemini:
		payload["contents"].([]obj)[0]["parts"] = []obj{{"inline_data": obj{"mime_type": "image/jpeg", "data": data}}, {"text": user}}
	case protocol == Responses:
		payload["input"] = []obj{{"role": "user", "content": []obj{{"type": "input_text", "text": user}, {"type": "input_image", "image_url": uri}}}}
	default:
		payload["messages"].([]obj)[1]["content"] = []obj{{"type": "text", "text": user}, {"type": "image_url", "image_url": obj{"url": uri}}}
	}
}
