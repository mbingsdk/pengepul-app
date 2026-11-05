package identity

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/smtp"
	"regexp"
	"strings"
	"time"
)

// Configuration selects official transports only. There is no environment flag
// enabling a production OTP mailbox, debug route, or unofficial WhatsApp bot.
type ContactDelivery struct {
	whatsapp *WhatsAppCloud
	email    *SMTPDelivery
}

func (d ContactDelivery) Available(channel string) bool {
	return channel == "WHATSAPP" && d.whatsapp != nil || channel == "EMAIL" && d.email != nil
}
func (d ContactDelivery) Send(ctx context.Context, channel, to, code string) error {
	switch channel {
	case "WHATSAPP":
		if d.whatsapp != nil {
			return d.whatsapp.Send(ctx, channel, to, code)
		}
	case "EMAIL":
		if d.email != nil {
			return d.email.Send(ctx, channel, to, code)
		}
	}
	return ErrDelivery
}

var digits = regexp.MustCompile(`^[0-9]{1,40}$`)
var templateName = regexp.MustCompile(`^[a-z0-9_]{1,512}$`)
var graphVersion = regexp.MustCompile(`^v[1-9][0-9]*\.0$`)
var languageCode = regexp.MustCompile(`^[a-z]{2}(_[A-Z]{2})?$`)

func ConfigureDelivery(getenv func(string) string) (Delivery, error) {
	out := ContactDelivery{}
	if getenv("AUTH_WHATSAPP_ACCESS_TOKEN") != "" {
		w := &WhatsAppCloud{Token: getenv("AUTH_WHATSAPP_ACCESS_TOKEN"), PhoneID: getenv("AUTH_WHATSAPP_PHONE_ID"), Version: getenv("AUTH_WHATSAPP_GRAPH_VERSION"), Template: getenv("AUTH_WHATSAPP_AUTH_TEMPLATE"), Language: getenv("AUTH_WHATSAPP_LANGUAGE")}
		if !digits.MatchString(w.PhoneID) || !graphVersion.MatchString(w.Version) || !templateName.MatchString(w.Template) || !languageCode.MatchString(w.Language) || strings.ContainsAny(w.Token, "\r\n") {
			return nil, errors.New("invalid official WhatsApp authentication template configuration")
		}
		w.client = &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		out.whatsapp = w
	}
	if getenv("AUTH_SMTP_HOST") != "" {
		sender, e := Email(getenv("AUTH_SMTP_FROM"))
		if e != nil {
			return nil, errors.New("invalid authentication email sender")
		}
		host := getenv("AUTH_SMTP_HOST")
		port := getenv("AUTH_SMTP_PORT")
		if strings.ContainsAny(host, "/:\r\n ") || !digits.MatchString(port) || getenv("AUTH_SMTP_USER") == "" || getenv("AUTH_SMTP_PASSWORD") == "" {
			return nil, errors.New("SMTP host, port and authenticated TLS configuration required")
		}
		out.email = &SMTPDelivery{Host: host, Port: port, User: getenv("AUTH_SMTP_USER"), Password: getenv("AUTH_SMTP_PASSWORD"), From: sender}
	}
	return out, nil
}

// Uses a pre-approved AUTHENTICATION copy-code template. HTTP acceptance means
// accepted by Meta, not delivered/read on the recipient's phone.
type WhatsAppCloud struct {
	Token, PhoneID, Version, Template, Language string
	client                                      *http.Client
}

func (w *WhatsAppCloud) Send(ctx context.Context, channel, to, code string) error {
	if channel != "WHATSAPP" || !Phone(to) || !regexp.MustCompile(`^[0-9]{8}$`).MatchString(code) {
		return ErrInvalid
	}
	parameter := map[string]string{"type": "text", "text": code}
	body := map[string]any{"messaging_product": "whatsapp", "to": strings.TrimPrefix(to, "+"), "type": "template", "template": map[string]any{"name": w.Template, "language": map[string]string{"code": w.Language}, "components": []any{
		map[string]any{"type": "body", "parameters": []any{parameter}}, map[string]any{"type": "button", "sub_type": "url", "index": "0", "parameters": []any{parameter}},
	}}}
	raw, e := json.Marshal(body)
	if e != nil {
		return ErrDelivery
	}
	req, e := http.NewRequestWithContext(ctx, "POST", "https://graph.facebook.com/"+w.Version+"/"+w.PhoneID+"/messages", bytes.NewReader(raw))
	if e != nil {
		return ErrDelivery
	}
	req.Header.Set("Authorization", "Bearer "+w.Token)
	req.Header.Set("Content-Type", "application/json")
	response, e := w.client.Do(req)
	if e != nil {
		return ErrDelivery
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return ErrDelivery
	}
	var out struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	if json.NewDecoder(io.LimitReader(response.Body, 8192)).Decode(&out) != nil || len(out.Messages) != 1 || out.Messages[0].ID == "" {
		return ErrDelivery
	}
	return nil
}

type SMTPDelivery struct{ Host, Port, User, Password, From string }

func (s *SMTPDelivery) Send(ctx context.Context, channel, to, code string) error {
	if channel != "EMAIL" || !regexp.MustCompile(`^[0-9]{8}$`).MatchString(code) {
		return ErrInvalid
	}
	recipient, e := Email(to)
	if e != nil {
		return ErrInvalid
	}
	conn, e := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", net.JoinHostPort(s.Host, s.Port))
	if e != nil {
		return ErrDelivery
	}
	defer conn.Close()
	deadline := time.Now().Add(5 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if conn.SetDeadline(deadline) != nil {
		return ErrDelivery
	}
	c, e := smtp.NewClient(conn, s.Host)
	if e != nil {
		return ErrDelivery
	}
	defer c.Close()
	if e = c.StartTLS(&tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}); e != nil {
		return ErrDelivery
	}
	if e = c.Auth(smtp.PlainAuth("", s.User, s.Password, s.Host)); e != nil {
		return ErrDelivery
	}
	if e = c.Mail(s.From); e != nil {
		return ErrDelivery
	}
	if e = c.Rcpt(recipient); e != nil {
		return ErrDelivery
	}
	writer, e := c.Data()
	if e != nil {
		return ErrDelivery
	}
	_, e = io.WriteString(writer, "From: "+s.From+"\r\nTo: "+recipient+"\r\nSubject: Kode verifikasi Lame\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nKode verifikasi Lame: "+code+"\r\nBerlaku 5 menit. Jangan bagikan kode ini.\r\n")
	if e != nil {
		return ErrDelivery
	}
	if e = writer.Close(); e != nil {
		return ErrDelivery
	}
	return nil
}
