package service

import (
	"bufio"
	"context"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
)

type fakeSMTPResult struct {
	Commands []string
	Data     string
}

func TestSMTPEmailSenderSendsMessage(t *testing.T) {
	addr, results := startFakeSMTPServer(t)
	host, portValue, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("SplitHostPort() error = %v", err)
	}
	port, err := strconv.Atoi(portValue)
	if err != nil {
		t.Fatalf("Atoi() error = %v", err)
	}
	sender, err := NewSMTPEmailSender(SMTPEmailSenderConfig{
		Host:    host,
		Port:    port,
		From:    "HaoHao <no-reply@haohao.local>",
		Timeout: time.Second,
	})
	if err != nil {
		t.Fatalf("NewSMTPEmailSender() error = %v", err)
	}

	err = sender.SendEmail(context.Background(), EmailMessage{
		ToEmail: "invitee@example.com",
		Subject: "Tenant invitation",
		Body:    "Open http://haohao.local/invitations/accept?token=test",
	})
	if err != nil {
		t.Fatalf("SendEmail() error = %v", err)
	}

	result := waitFakeSMTPResult(t, results)
	commands := strings.Join(result.Commands, "\n")
	if !strings.Contains(commands, "MAIL FROM:<no-reply@haohao.local>") {
		t.Fatalf("SMTP commands missing MAIL FROM: %s", commands)
	}
	if !strings.Contains(commands, "RCPT TO:<invitee@example.com>") {
		t.Fatalf("SMTP commands missing RCPT TO: %s", commands)
	}
	for _, want := range []string{
		`From: "HaoHao" <no-reply@haohao.local>`,
		"To: <invitee@example.com>",
		"Subject: Tenant invitation",
		"Content-Type: text/plain; charset=UTF-8",
		"Open http://haohao.local/invitations/accept?token=test",
	} {
		if !strings.Contains(result.Data, want) {
			t.Fatalf("SMTP DATA missing %q in:\n%s", want, result.Data)
		}
	}
}

func startFakeSMTPServer(t *testing.T) (string, <-chan fakeSMTPResult) {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	results := make(chan fakeSMTPResult, 1)
	t.Cleanup(func() {
		_ = ln.Close()
	})

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		reader := bufio.NewReader(conn)
		write := func(value string) {
			_, _ = conn.Write([]byte(value))
		}
		write("220 fake smtp\r\n")

		var commands []string
		var data strings.Builder
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			command := strings.TrimRight(line, "\r\n")
			commands = append(commands, command)
			upper := strings.ToUpper(command)
			switch {
			case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
				write("250-localhost\r\n250 OK\r\n")
			case strings.HasPrefix(upper, "MAIL FROM:"):
				write("250 OK\r\n")
			case strings.HasPrefix(upper, "RCPT TO:"):
				write("250 OK\r\n")
			case upper == "DATA":
				write("354 End data with <CR><LF>.<CR><LF>\r\n")
				for {
					dataLine, err := reader.ReadString('\n')
					if err != nil {
						return
					}
					if dataLine == ".\r\n" {
						break
					}
					data.WriteString(dataLine)
				}
				write("250 queued\r\n")
			case upper == "QUIT":
				write("221 bye\r\n")
				results <- fakeSMTPResult{Commands: commands, Data: data.String()}
				return
			default:
				write("250 OK\r\n")
			}
		}
	}()

	return ln.Addr().String(), results
}

func waitFakeSMTPResult(t *testing.T, results <-chan fakeSMTPResult) fakeSMTPResult {
	t.Helper()

	select {
	case result := <-results:
		return result
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for fake SMTP result")
		return fakeSMTPResult{}
	}
}
