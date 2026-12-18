package main

import (
	"github.com/egoist/mygo/plugins/push"
	"woody/internal/companion"
)

func setupPush(m *companion.Model) {
	m.ConfigurePush("apns", push.Register)
	push.OnToken(m.PushToken)
	push.OnMessage(m.PushMessage)
	push.OnOpened(m.OpenPush)
}
