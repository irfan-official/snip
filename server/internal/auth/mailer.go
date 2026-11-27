package auth

import (
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"strings"
)

type Mailer struct {
	host      string
	port      string
	username  string
	password  string
	from      *mail.Address
	contactTo *mail.Address
}

func NewMailerFromEnv() (*Mailer, error) {
	host := strings.TrimSpace(os.Getenv("SMTP_HOST"))
	if host == "" {
		host = "smtp.gmail.com"
	}
	port := strings.TrimSpace(os.Getenv("SMTP_PORT"))
	if port == "" {
		port = "587"
	}
	username := strings.TrimSpace(os.Getenv("SMTP_USER"))
	password := os.Getenv("SMTP_PASSWORD")
	fromValue := strings.TrimSpace(os.Getenv("SMTP_FROM"))
	if username == "" || password == "" || fromValue == "" {
		return nil, fmt.Errorf("SMTP_USER, SMTP_PASSWORD, and SMTP_FROM must be configured")
	}

	from, err := mail.ParseAddress(fromValue)
	if err != nil {
		return nil, fmt.Errorf("parse SMTP_FROM: %w", err)
	}
	contactValue := strings.TrimSpace(os.Getenv("CONTACT_TO"))
	if contactValue == "" {
		contactValue = "irfanofficial.work@gmail.com"
	}
	contactTo, err := mail.ParseAddress(contactValue)
	if err != nil {
		return nil, fmt.Errorf("parse CONTACT_TO: %w", err)
	}

	return &Mailer{
		host:      host,
		port:      port,
		username:  username,
		password:  password,
		from:      from,
		contactTo: contactTo,
	}, nil
}

func (m *Mailer) SendCode(to, code, purpose string) error {
	subject := "Your Snip verification code"
	action := "sign in"
	switch purpose {
	case codePurposeRegister:
		action = "verify your email address and create your account"
	case codePurposeReset:
		action = "reset your password"
	}
	body := fmt.Sprintf("Your code to %s is %s.\r\n\r\nThis code expires in 10 minutes. If you did not request it, you can ignore this email.\r\n", action, code)
	return m.send(to, subject, body, "")
}

func (m *Mailer) SendContact(name, fromEmail, message string) error {
	replyTo, err := mail.ParseAddress(fromEmail)
	if err != nil {
		return fmt.Errorf("parse contact reply address: %w", err)
	}
	body := fmt.Sprintf("New message from the Snip contact form\r\n\r\nName: %s\r\nEmail: %s\r\n\r\n%s\r\n", name, replyTo.Address, message)
	return m.send(m.contactTo.Address, "New message from Snip", body, replyTo.String())
}

func (m *Mailer) send(to, subject, body, replyTo string) error {
	recipient, err := mail.ParseAddress(to)
	if err != nil {
		return fmt.Errorf("parse email recipient: %w", err)
	}
	message := "From: " + m.from.String() + "\r\n"
	message += "To: " + recipient.String() + "\r\n"
	if replyTo != "" {
		message += "Reply-To: " + replyTo + "\r\n"
	}
	message += "Subject: " + subject + "\r\n"
	message += "MIME-Version: 1.0\r\n"
	message += "Content-Type: text/plain; charset=UTF-8\r\n"
	message += "\r\n" + body

	address := net.JoinHostPort(m.host, m.port)
	auth := smtp.PlainAuth("", m.username, m.password, m.host)
	if err := smtp.SendMail(address, auth, m.from.Address, []string{recipient.Address}, []byte(message)); err != nil {
		return fmt.Errorf("send email: %w", err)
	}
	return nil
}
