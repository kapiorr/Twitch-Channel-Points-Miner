package chat

import (
	"context"
	"io"
	"log"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTwitchLink(t *testing.T) {
	if want := "irc.chat.twitch.tv:6697"; twitchAddress != want {
		t.Errorf("address = %q, want %q, where Twitch takes encrypted connections", twitchAddress, want)
	}
}

func TestDialTLS(t *testing.T) {
	t.Run("a server with a certificate nobody trusts", func(t *testing.T) {
		server := httptest.NewUnstartedServer(nil)
		server.Config.ErrorLog = log.New(io.Discard, "", 0)
		server.StartTLS()
		defer server.Close()

		conn, err := dialTLS(context.Background(), server.Listener.Addr().String())

		if err == nil {
			conn.Close()
		}
		if err == nil || !strings.Contains(err.Error(), "certificate") {
			t.Errorf("error = %v, want one about the certificate", err)
		}
	})

	t.Run("a server that doesn't encrypt", func(t *testing.T) {
		server := httptest.NewServer(nil)
		defer server.Close()

		conn, err := dialTLS(context.Background(), server.Listener.Addr().String())

		if err == nil {
			conn.Close()
			t.Error("connected without encryption, want an error")
		}
	})
}

func TestClient_refusedAgainAndAgain(t *testing.T) {
	client, irc, _ := setup(clientOptions{token: "token"})
	client.Start()

	for _, want := range []time.Duration{5 * time.Second, 10 * time.Second, 20 * time.Second} {
		conn := irc.Accept(t)
		conn.Lines(t, 3)
		conn.Send(t, authFailed)
		checkSlept(t, irc, want)
		irc.Wake()
	}
	conn := irc.Accept(t)
	conn.Lines(t, 3)
	conn.Close()
	checkSlept(t, irc, 5*time.Second)
	irc.StopParked(client.Stop)
}

func TestClient_quietConnection(t *testing.T) {
	t.Run("a dead one", func(t *testing.T) {
		client, irc, logger := setup(clientOptions{token: "token"})
		client.link.quiet = 5 * time.Millisecond
		conn := connected(t, client, irc)

		if got, want := conn.Line(t), "PING :alive"; got != want {
			t.Errorf("client sent %q, want %q", got, want)
		}

		checkSlept(t, irc, 5*time.Second)
		checkEntries(t, logger, []logEntry{{Level: "error", Text: "chat #chan error: the connection stopped answering"}})
		irc.StopParked(client.Stop)
	})

	t.Run("one that answers", func(t *testing.T) {
		client, irc, logger := setup(clientOptions{token: "token"})
		client.link.quiet = 50 * time.Millisecond
		conn := connected(t, client, irc)

		for i := 0; i < 2; i++ {
			conn.Line(t)
			conn.Send(t, ":tmi.twitch.tv PONG tmi.twitch.tv :alive")
		}

		client.Stop()
		checkEntries(t, logger, nil)
	})
}
