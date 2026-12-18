package main

import (
	"context"
	"encoding/json"

	"github.com/egoist/mygo"
	"woody/internal/companion"
)

// Set at build time from the public Android client in google-services.json.
// Never include the host's service account file in a mobile build.
var firebase map[string]string

func setupPush(m *companion.Model) {
	plugin := mygo.Native("woodyFCM")
	if firebase == nil {
		m.ConfigurePush("fcm", nil)
		return
	}
	m.ConfigurePush("fcm", func(ctx context.Context) (string, error) {
		var result struct{ Token string }
		err := plugin.Call(ctx, "register", firebase, &result)
		return result.Token, err
	})
	plugin.On("token", func(data []byte) {
		var token string
		if json.Unmarshal(data, &token) == nil {
			m.PushToken(token)
		}
	})
	plugin.On("message", m.PushMessage)
	plugin.On("opened", m.OpenPush)
	go plugin.Call(context.Background(), "listen", nil, nil)
}
