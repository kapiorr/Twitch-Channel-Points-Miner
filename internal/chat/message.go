package chat

import (
	"fmt"
	"strings"
)

// isAuthFailure reports whether a line from Twitch says the login was refused.
// Only a NOTICE counts: a chat message quoting the words is not a refusal.
func isAuthFailure(line string) bool {
	command, text, _ := strings.Cut(line, " :")
	return strings.Contains(command, " NOTICE ") && strings.Contains(strings.ToLower(text), "authentication failed")
}

// parsePrivmsg splits a chat message line into who wrote it and what they
// wrote. ok is false for a line that carries no chat message.
func parsePrivmsg(line string) (nick, msg string, ok bool) {
	if !strings.Contains(line, "PRIVMSG") {
		return "", "", false
	}
	parts := strings.SplitN(line, " :", 2)
	if len(parts) != 2 {
		return "", "", false
	}
	msg = parts[1]
	prefix := parts[0]
	if strings.HasPrefix(prefix, ":") {
		prefix = strings.TrimPrefix(prefix, ":")
		if idx := strings.Index(prefix, "!"); idx > 0 {
			nick = prefix[:idx]
		}
	}
	return nick, msg, true
}

// mentions reports whether msg names username, which is in lower case: as
// @username, or, when bareName is set, as the name alone. A longer name or
// word that contains it is not a mention.
func mentions(msg, username string, bareName bool) bool {
	if username == "" {
		return false
	}
	msg = strings.ToLower(msg)
	for at := 0; ; at++ {
		found := strings.Index(msg[at:], username)
		if found < 0 {
			return false
		}
		at += found
		end := at + len(username)
		if end < len(msg) && isNameByte(msg[end]) {
			continue
		}
		if at > 0 && msg[at-1] == '@' {
			return true
		}
		if bareName && (at == 0 || !isNameByte(msg[at-1])) {
			return true
		}
	}
}

// isNameByte reports whether c can be part of a Twitch login.
func isNameByte(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
}

// mentionLine is what the log says about a mention.
func mentionLine(nick, channel, msg string) string {
	displayNick := nick
	if displayNick == "" {
		displayNick = "unknown"
	}
	return fmt.Sprintf("%s at #%s wrote: %s", displayNick, channel, msg)
}
