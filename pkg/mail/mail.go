package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"time"
)

const (
	SecurityStartTLS = "starttls"
	SecurityTLS      = "tls"
	SecurityNone     = "none"
	dialTimeout      = 15 * time.Second
)

var ErrNotConfigured = errors.New("outgoing mail is not configured")

type Config struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
	Name     string
	Security string
}

type Message struct {
	To          string
	Subject     string
	Body        string
	HTML        string
	Unsubscribe string
}

func (c Config) Enabled() bool {
	return c.Host != "" && c.From != ""
}

func (c Config) port() int {
	switch {
	case c.Port > 0:
		return c.Port
	case c.Security == SecurityTLS:
		return 465
	default:
		return 587
	}
}

func Send(ctx context.Context, config Config, message Message) error {
	if !config.Enabled() {
		return ErrNotConfigured
	}

	if strings.ContainsAny(message.To+message.Subject+message.Unsubscribe+config.From, "\r\n") {
		return errors.New("invalid mail header")
	}

	address := net.JoinHostPort(config.Host, strconv.Itoa(config.port()))
	dialer := &net.Dialer{Timeout: dialTimeout}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()

	var conn net.Conn
	var err error
	if config.Security == SecurityTLS {
		conn, err = (&tls.Dialer{NetDialer: dialer, Config: &tls.Config{ServerName: config.Host, MinVersion: tls.VersionTLS12}}).DialContext(ctx, "tcp", address)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", address)
	}

	if err != nil {
		return err
	}

	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}

	client, err := smtp.NewClient(conn, config.Host)
	if err != nil {
		_ = conn.Close()
		return err
	}

	defer func() { _ = client.Close() }()
	return deliver(client, config, message)
}

func deliver(client *smtp.Client, config Config, message Message) error {
	if config.Security == SecurityStartTLS || config.Security == "" {
		if err := client.StartTLS(&tls.Config{ServerName: config.Host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("starttls: %w", err)
		}
	}

	if config.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", config.Username, config.Password, config.Host)); err != nil {
			return fmt.Errorf("auth: %w", err)
		}
	}

	if err := client.Mail(config.From); err != nil {
		return err
	}

	if err := client.Rcpt(message.To); err != nil {
		return err
	}

	writer, err := client.Data()
	if err != nil {
		return err
	}

	if _, err := writer.Write(compose(config.sender(), config.From, message)); err != nil {
		return err
	}

	if err := writer.Close(); err != nil {
		return err
	}

	return client.Quit()
}

func (c Config) sender() string {
	if c.Name != "" {
		return c.Name
	}

	return "Routier"
}

func compose(name, from string, message Message) []byte {
	var body bytes.Buffer
	parts := multipart.NewWriter(&body)
	headers := []string{
		"From: " + mime.QEncoding.Encode("utf-8", name) + " <" + from + ">",
		"To: " + message.To,
		"Subject: " + mime.QEncoding.Encode("utf-8", message.Subject),
		"Date: " + time.Now().UTC().Format(time.RFC1123Z),
		"Message-ID: " + messageID(from),
		"MIME-Version: 1.0",
	}
	if message.Unsubscribe != "" {
		headers = append(headers, "List-Unsubscribe: <"+message.Unsubscribe+">", "List-Unsubscribe-Post: List-Unsubscribe=One-Click")
	}

	if message.HTML == "" {
		headers = append(headers, "Content-Type: text/plain; charset=utf-8", "Content-Transfer-Encoding: quoted-printable")
		return []byte(strings.Join(headers, "\r\n") + "\r\n\r\n" + quoted(message.Body))
	}

	headers = append(headers, "Content-Type: multipart/alternative; boundary=\""+parts.Boundary()+"\"")
	writePart(parts, "text/plain; charset=utf-8", message.Body)
	writePart(parts, "text/html; charset=utf-8", message.HTML)
	_ = parts.Close()
	return []byte(strings.Join(headers, "\r\n") + "\r\n\r\n" + body.String())
}

func writePart(parts *multipart.Writer, contentType, content string) {
	header := textproto.MIMEHeader{}
	header.Set("Content-Type", contentType)
	header.Set("Content-Transfer-Encoding", "quoted-printable")
	part, err := parts.CreatePart(header)
	if err != nil {
		return
	}

	_, _ = part.Write([]byte(quoted(content)))
}

func quoted(content string) string {
	var out bytes.Buffer
	writer := quotedprintable.NewWriter(&out)
	_, _ = writer.Write([]byte(strings.ReplaceAll(content, "\r\n", "\n")))
	_ = writer.Close()
	return out.String()
}

func messageID(from string) string {
	random := make([]byte, 12)
	_, _ = rand.Read(random)
	_, domain, found := strings.Cut(from, "@")
	if !found || domain == "" {
		domain = "routier.local"
	}

	return "<" + hex.EncodeToString(random) + "@" + domain + ">"
}
