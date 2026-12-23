package rcon

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/james4k/rcon"
)

var (
	// ErrInvalidArgument is returned for an argument that cannot be sent to the server.
	ErrInvalidArgument = errors.New("invalid argument")
	// ErrPlayerNotFound is returned when the server has no such player online.
	ErrPlayerNotFound = errors.New("player not found")
)

const (
	// playerNotFoundOutput is the output of vanilla 1.13 and later for a player who is not online.
	playerNotFoundOutput = "No player was found"
	// legacyPlayerNotFoundFormat is the output of vanilla 1.12, which contains the name of the player.
	legacyPlayerNotFoundFormat = "Player '%s' cannot be found"
)

// maxTextLength is the maximum length of a message or reason in UTF-16 code units.
// Minecraft 26.4.1 rejects a longer one with a normal output, which would look like a success.
const maxTextLength = 256

var (
	// playerPattern matches the characters of an unquoted Minecraft argument, so it excludes selectors and spaces.
	// 36 characters leave room for a UUID and for the prefixes that Bedrock proxies add.
	playerPattern = regexp.MustCompile(`\A[A-Za-z0-9_.+-]{1,36}\z`)
	// selectorPattern matches the selectors that Minecraft replaces in the text of `say` and `kick`,
	// even within a word.
	// Repeated selectors can make the echo of a command longer than one RCON packet.
	selectorPattern = regexp.MustCompile(`@[aenprs]`)
)

// Kick kicks a player from the server. An empty reason means no reason.
func Kick(remoteConsole Console, player, reason string) (string, error) {
	if err := validatePlayer(player); err != nil {
		return "", err
	}
	reason, err := normalizeSelectorFreeText(reason)
	if err != nil {
		return "", err
	}
	command := []string{"kick", player}
	if reason != "" {
		command = append(command, reason)
	}
	out, err := execPlayerCommand(remoteConsole, command...)
	if err != nil {
		return "", err
	}
	return out, checkPlayerFound(player, out)
}

// Say sends a message to all players.
func Say(remoteConsole Console, message string) (string, error) {
	message, err := normalizeSelectorFreeText(message)
	if err != nil {
		return "", err
	}
	if err = validateMessage(message); err != nil {
		return "", err
	}
	return execPlayerCommand(remoteConsole, "say", message)
}

// Tell sends a message to a player, which looks the same to the player as the message of `tell`.
// It uses `tellraw`, because the server writes the output of `tell` asynchronously,
// so that it can be added to the response of the next command on the shared connection.
func Tell(remoteConsole Console, player, message string) (string, error) {
	if err := validatePlayer(player); err != nil {
		return "", err
	}
	message, err := normalizeText(message)
	if err != nil {
		return "", err
	}
	if err = validateMessage(message); err != nil {
		return "", err
	}
	component, err := incomingMessage(message)
	if err != nil {
		return "", err
	}
	out, err := execPlayerCommand(remoteConsole, "tellraw", player, component)
	if err != nil {
		return "", err
	}
	return out, checkPlayerFound(player, out)
}

func validatePlayer(player string) error {
	if !playerPattern.MatchString(player) {
		return fmt.Errorf("%w: player must match %s", ErrInvalidArgument, playerPattern)
	}
	return nil
}

// textComponent is the JSON text component of `tellraw`.
type textComponent struct {
	Translate string   `json:"translate"`
	With      []string `json:"with"`
	Color     string   `json:"color"`
	Italic    bool     `json:"italic"`
}

// incomingMessage returns the component that `tell` shows to the receiver of a message from RCON.
func incomingMessage(message string) (string, error) {
	var b strings.Builder
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(textComponent{
		Translate: "commands.message.display.incoming",
		With:      []string{"Rcon", message},
		Color:     "gray",
		Italic:    true,
	}); err != nil {
		return "", fmt.Errorf("failed to encode the message: %w", err)
	}
	return strings.TrimSuffix(b.String(), "\n"), nil
}

// normalizeText validates text and removes the surrounding spaces.
// It validates the original text, so that a leading or trailing newline is rejected instead of removed.
// The errors do not contain the text, because they are logged.
func normalizeText(text string) (string, error) {
	if strings.ContainsFunc(text, unicode.IsControl) {
		return "", fmt.Errorf("%w: text must not contain control characters", ErrInvalidArgument)
	}
	text = strings.TrimSpace(text)
	length := 0
	for _, r := range text {
		length += utf16.RuneLen(r)
	}
	if length > maxTextLength {
		return "", fmt.Errorf("%w: text must be at most %d UTF-16 code units", ErrInvalidArgument, maxTextLength)
	}
	return text, nil
}

// normalizeSelectorFreeText is normalizeText for a command that replaces selectors in the text.
func normalizeSelectorFreeText(text string) (string, error) {
	if selectorPattern.MatchString(text) {
		return "", fmt.Errorf("%w: text must not contain a selector such as @a", ErrInvalidArgument)
	}
	return normalizeText(text)
}

// validateMessage rejects an empty normalized message.
func validateMessage(message string) error {
	if message == "" {
		return fmt.Errorf("%w: message must not be empty", ErrInvalidArgument)
	}
	return nil
}

func execPlayerCommand(remoteConsole Console, command ...string) (string, error) {
	out, err := exec(remoteConsole, command...)
	if errors.Is(err, rcon.ErrCommandTooLong) {
		return "", fmt.Errorf("%w: %w", ErrInvalidArgument, err)
	}
	return out, err
}

// checkPlayerFound returns ErrPlayerNotFound if the whole output says so.
// The output of other results can contain the same text, because `kick` echoes the reason.
func checkPlayerFound(player, out string) error {
	out = strings.TrimSpace(formatCodePattern.ReplaceAllString(out, ""))
	if out == playerNotFoundOutput || out == fmt.Sprintf(legacyPlayerNotFoundFormat, player) {
		return ErrPlayerNotFound
	}
	return nil
}
