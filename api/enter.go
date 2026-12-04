package api

import (
	"linkstar/api/auth_api"
	"linkstar/api/cert_api"
	"linkstar/api/ddns_api"
	"linkstar/api/home_api"
	"linkstar/api/notify_api"
	"linkstar/api/proxy_api"
	"linkstar/api/stun_api"
	"linkstar/api/system_api"
	"linkstar/api/webhook_api"
)

type Api struct {
	StunApi    stun_api.StunApi
	HomeApi    home_api.HomeApi
	DdnsApi    ddns_api.DdnsApi
	CertApi    cert_api.CertApi
	ProxyApi   proxy_api.ProxyApi
	WebhookApi webhook_api.WebhookApi
	NotifyApi  notify_api.NotifyApi
	AuthApi    auth_api.AuthApi
	SystemApi  system_api.SystemApi
}

var App = new(Api)
