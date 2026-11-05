package identity

import (
	"context"
	"net/http"
	"net/url"
)

func (h *HTTP) onboardingHTTP(ctx context.Context, w http.ResponseWriter, r *http.Request, token, client, csrf, ip string) bool {
	switch r.Method + " " + r.URL.Path {
	case "POST /v1/auth/installations":
		var in InstallationRequest
		if e := decode(w, r, &in); e != nil {
			failure(w, e)
			return true
		}
		if e := h.Store.RegisterInstallation(ctx, token, client, csrf, in); e != nil {
			failure(w, e)
		} else {
			send(w, 200, map[string]bool{"registered": true})
		}
	case "POST /v1/auth/device-access":
		var in InstallationRequest
		if e := decode(w, r, &in); e != nil {
			failure(w, e)
			return true
		}
		out, e := h.Store.DeviceAccess(ctx, token, client, csrf, in)
		if e != nil {
			failure(w, e)
		} else {
			send(w, 200, map[string]any{"items": out})
		}
	case "GET /v1/auth/invitations":
		out, e := h.Store.MyInvitations(ctx, token, client)
		if e != nil {
			failure(w, e)
		} else {
			send(w, 200, map[string]any{"items": out})
		}
	case "GET /v1/auth/operations":
		q, e := singleQuery(r, "operation_id")
		if e != nil {
			failure(w, e)
			return true
		}
		out, e := h.Store.OnboardingReceipt(ctx, token, client, q)
		if e != nil {
			failure(w, e)
		} else {
			send(w, 200, out)
		}
	case "POST /v1/auth/platform/tenants":
		var in CreateTenant
		if e := decode(w, r, &in); e != nil {
			failure(w, e)
			return true
		}
		out, e := h.Store.CreateTenant(ctx, token, client, csrf, in)
		if e != nil {
			failure(w, e)
		} else {
			send(w, 200, out)
		}
	case "GET /v1/auth/platform/invitations":
		q, e := singleQuery(r, "business_id")
		if e != nil {
			failure(w, e)
			return true
		}
		out, e := h.Store.Invitations(ctx, token, client, q)
		if e != nil {
			failure(w, e)
		} else {
			send(w, 200, map[string]any{"items": out})
		}
	case "POST /v1/auth/platform/invitations/resend":
		var in ResendInvitation
		if e := decode(w, r, &in); e != nil {
			failure(w, e)
			return true
		}
		out, e := h.Store.ResendInvitation(ctx, token, client, csrf, in)
		if e != nil {
			failure(w, e)
		} else {
			send(w, 200, out)
		}
	case "POST /v1/auth/register":
		var in RegisterRequest
		if e := decode(w, r, &in); e != nil {
			failure(w, e)
			return true
		}
		out, e := h.Store.RegisterAccount(ctx, in, client, ip)
		if e != nil {
			failure(w, e)
		} else {
			send(w, 202, out)
		}
	case "POST /v1/auth/invitations/activate":
		var in ActivateInvitation
		if e := decode(w, r, &in); e != nil {
			failure(w, e)
			return true
		}
		if e := h.Store.ActivateInvitation(ctx, token, client, csrf, in); e != nil {
			failure(w, e)
		} else {
			send(w, 200, map[string]bool{"activated": true})
		}
	case "GET /v1/auth/memberships":
		out, e := h.Store.Memberships(ctx, token, client)
		if e != nil {
			failure(w, e)
		} else {
			send(w, 200, map[string]any{"items": out})
		}
	case "POST /v1/auth/applications":
		var in ApplyBusiness
		if e := decode(w, r, &in); e != nil {
			failure(w, e)
			return true
		}
		out, e := h.Store.ApplyBusiness(ctx, token, client, csrf, in)
		if e != nil {
			failure(w, e)
		} else {
			send(w, 200, out)
		}
	case "GET /v1/auth/applications", "GET /v1/auth/platform/applications":
		q, e := singleQuery(r, "cursor")
		if e != nil {
			failure(w, e)
			return true
		}
		out, e := h.Store.Applications(ctx, token, client, q, r.URL.Path == "/v1/auth/platform/applications")
		if e != nil {
			failure(w, e)
		} else {
			send(w, 200, out)
		}
	case "POST /v1/auth/platform/applications/decide":
		var in DecideApplication
		if e := decode(w, r, &in); e != nil {
			failure(w, e)
			return true
		}
		out, e := h.Store.DecideApplication(ctx, token, client, csrf, in)
		if e != nil {
			failure(w, e)
		} else {
			send(w, 200, out)
		}
	default:
		return false
	}
	return true
}
func singleQuery(r *http.Request, key string) (string, error) {
	if len(r.URL.RawQuery) > 1024 {
		return "", ErrInvalid
	}
	q, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil {
		return "", ErrInvalid
	}
	for k, v := range q {
		if k != key || len(v) != 1 {
			return "", ErrInvalid
		}
	}
	return q.Get(key), nil
}
