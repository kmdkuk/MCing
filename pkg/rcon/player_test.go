package rcon

import (
	"errors"
	"strings"
	"testing"

	"github.com/james4k/rcon"
)

// respondingConsole returns a console that records the commands and responds to them with output.
func respondingConsole(commands *[]string, output string) *MockConsole {
	return &MockConsole{
		WriteFunc: func(cmd string) (int, error) {
			*commands = append(*commands, cmd)
			return 1, nil
		},
		ReadFunc: func() (string, int, error) {
			return output, 1, nil
		},
	}
}

func kick(player, reason string) func(Console) (string, error) {
	return func(c Console) (string, error) { return Kick(c, player, reason) }
}

func say(message string) func(Console) (string, error) {
	return func(c Console) (string, error) { return Say(c, message) }
}

func tell(player, message string) func(Console) (string, error) {
	return func(c Console) (string, error) { return Tell(c, player, message) }
}

// tellCommand returns the command of Tell for a message that is already escaped for JSON.
func tellCommand(player, escaped string) string {
	return "tellraw " + player + ` {"translate":"commands.message.display.incoming","with":["Rcon","` + escaped +
		`"],"color":"gray","italic":true}`
}

func TestPlayerCommands(t *testing.T) {
	const uuid = "069a79f4-44e9-4726-a5be-fca90e38aaf5"
	tests := []struct {
		name    string
		run     func(Console) (string, error)
		command string
	}{
		{name: "kick without reason", run: kick("alice", ""), command: "kick alice"},
		{name: "kick with reason", run: kick("alice", "be nice"), command: "kick alice be nice"},
		{name: "say", run: say("hello all"), command: "say hello all"},
		{name: "tell", run: tell("alice", "hello"), command: tellCommand("alice", "hello")},
		{name: "trimmed reason", run: kick("alice", "  be nice  "), command: "kick alice be nice"},
		{name: "trimmed message of say", run: say("  hello  "), command: "say hello"},
		{name: "trimmed message of tell", run: tell("alice", "  hello  "), command: tellCommand("alice", "hello")},
		{name: "quote in tell", run: tell("alice", `say "hi"`), command: tellCommand("alice", `say \"hi\"`)},
		{name: "backslash in tell", run: tell("alice", `a\b`), command: tellCommand("alice", `a\\b`)},
		{name: "tag in tell", run: tell("alice", "<b>"), command: tellCommand("alice", "<b>")},
		{name: "mention in tell", run: tell("alice", "@alice"), command: tellCommand("alice", "@alice")},
		{
			name:    "address in tell",
			run:     tell("alice", "admin@example.com"),
			command: tellCommand("alice", "admin@example.com"),
		},
		{name: "multibyte message of tell", run: tell("alice", "こんにちは"), command: tellCommand("alice", "こんにちは")},
		{name: "reason of spaces", run: kick("alice", "   "), command: "kick alice"},
		{name: "multibyte message", run: say("こんにちは"), command: "say こんにちは"},
		{name: "at sign without selector", run: say("mail me@xyz"), command: "say mail me@xyz"},
		{name: "bedrock player", run: kick(".Bedrock_1", ""), command: "kick .Bedrock_1"},
		{name: "uuid", run: tell(uuid, "hi"), command: tellCommand(uuid, "hi")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: a server that responds to a command
			var commands []string
			console := respondingConsole(&commands, "output")

			// When: the command is run
			out, err := tt.run(console)
			// Then: one command is sent and its output is returned
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if out != "output" {
				t.Errorf("output = %q, want %q", out, "output")
			}
			if len(commands) != 1 || commands[0] != tt.command {
				t.Errorf("commands = %q, want %q", commands, tt.command)
			}
		})
	}
}

func TestPlayerCommandsInvalidArgument(t *testing.T) {
	tests := []struct {
		name string
		run  func(Console) (string, error)
	}{
		{name: "empty player", run: kick("", "")},
		{name: "selector as player", run: kick("@a", "")},
		{name: "player with space", run: kick("a b", "")},
		{name: "player with surrounding spaces", run: kick(" alice ", "")},
		{name: "player with newline", run: tell("alice\n", "hi")},
		{name: "player of 37 characters", run: tell(strings.Repeat("a", 37), "hi")},
		{name: "empty message of say", run: say("")},
		{name: "empty message of tell", run: tell("alice", "")},
		{name: "message of spaces", run: say("   ")},
		{name: "leading newline", run: say("\nhello")},
		{name: "inner newline", run: say("hel\nlo")},
		{name: "trailing newline", run: say("hello\n")},
		{name: "carriage return", run: say("hello\r")},
		{name: "tab", run: tell("alice", "hel\tlo")},
		{name: "null", run: say("hello\x00")},
		{name: "selector @a", run: say("hi @a")},
		{name: "selector @e", run: say("hi @e")},
		{name: "selector @n", run: say("hi @n")},
		{name: "selector @p", run: say("hi @p")},
		{name: "selector @r", run: say("hi @r")},
		{name: "selector @s", run: say("hi @s")},
		{name: "selector within a word", run: say("hi @alice")},
		{name: "mention in reason", run: kick("alice", "@alice")},
		{name: "newline as reason", run: kick("alice", "\n")},
		{name: "selector in reason", run: kick("alice", "bye @e")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: a server that records the commands
			var commands []string
			console := respondingConsole(&commands, "")

			// When: the command is run with an invalid argument
			_, err := tt.run(console)

			// Then: it is rejected and nothing is sent
			if !errors.Is(err, ErrInvalidArgument) {
				t.Errorf("error = %v, want ErrInvalidArgument", err)
			}
			if len(commands) != 0 {
				t.Errorf("unexpected commands: %q", commands)
			}
		})
	}
}

func TestPlayerCommandsTextLength(t *testing.T) {
	commands := []struct {
		name string
		run  func(text string) func(Console) (string, error)
	}{
		{name: "kick", run: func(text string) func(Console) (string, error) { return kick("alice", text) }},
		{name: "say", run: say},
		{name: "tell", run: func(text string) func(Console) (string, error) { return tell("alice", text) }},
	}
	texts := []struct {
		name     string
		text     string
		accepted bool
	}{
		{name: "256 units", text: strings.Repeat("a", 256), accepted: true},
		{name: "257 units", text: strings.Repeat("a", 257), accepted: false},
		{name: "128 emoji", text: strings.Repeat("😀", 128), accepted: true},
		{name: "129 emoji", text: strings.Repeat("😀", 129), accepted: false},
		{name: "256 units with spaces", text: "  " + strings.Repeat("a", 256) + "  ", accepted: true},
	}

	for _, c := range commands {
		for _, tt := range texts {
			t.Run(c.name+" "+tt.name, func(t *testing.T) {
				// Given: a server that records the commands
				var written []string
				console := respondingConsole(&written, "")

				// When: the command is run with a text around the limit
				_, err := c.run(tt.text)(console)

				// Then: only a text over the limit is rejected
				if tt.accepted {
					if err != nil || len(written) != 1 {
						t.Errorf("error = %v, commands = %d, want one command", err, len(written))
					}
					return
				}
				if !errors.Is(err, ErrInvalidArgument) || len(written) != 0 {
					t.Errorf("error = %v, commands = %d, want ErrInvalidArgument", err, len(written))
				}
			})
		}
	}
}

func TestPlayerCommandsPlayerNotFound(t *testing.T) {
	tests := []struct {
		name     string
		run      func(Console) (string, error)
		output   string
		notFound bool
	}{
		{name: "kick", run: kick("alice", ""), output: "No player was found", notFound: true},
		{name: "tell", run: tell("alice", "hi"), output: "No player was found", notFound: true},
		{name: "formatting code", run: kick("alice", ""), output: "§cNo player was found", notFound: true},
		{name: "kick on 1.12", run: kick("alice", ""), output: "Player 'alice' cannot be found", notFound: true},
		{name: "tell on 1.12", run: tell("alice", "hi"), output: "Player 'alice' cannot be found", notFound: true},
		{
			name:     "echo of kick on 1.12",
			run:      kick("alice", "Player 'alice' cannot be found"),
			output:   "Kicked alice from the game: 'Player 'alice' cannot be found'",
			notFound: false,
		},
		{
			name:     "echo of kick",
			run:      kick("alice", "No player was found"),
			output:   "Kicked alice: No player was found",
			notFound: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: a server that responds with the output
			var commands []string
			console := respondingConsole(&commands, tt.output)

			// When: the command is run
			_, err := tt.run(console)

			// Then: only the whole output is taken as a missing player
			if errors.Is(err, ErrPlayerNotFound) != tt.notFound {
				t.Errorf("error = %v, want not found %v", err, tt.notFound)
			}
			if !tt.notFound && err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

func TestPlayerCommandsWriteError(t *testing.T) {
	// U+2028 is escaped to six bytes in JSON. The letters keep it from being trimmed as a space.
	escaped := "a" + strings.Repeat("\u2028", 254) + "a"
	tests := []struct {
		name            string
		run             func(Console) (string, error)
		writeErr        error
		invalidArgument bool
		overLimit       bool
	}{
		{
			name:            "command too long",
			run:             say("hello"),
			writeErr:        rcon.ErrCommandTooLong,
			invalidArgument: true,
			overLimit:       false,
		},
		{
			name:            "escaped tell too long",
			run:             tell("alice", escaped),
			writeErr:        rcon.ErrCommandTooLong,
			invalidArgument: true,
			overLimit:       true,
		},
		{
			name:            "other error",
			run:             say("hello"),
			writeErr:        errors.New("write error"),
			invalidArgument: false,
			overLimit:       false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: a connection that fails to write
			console := &MockConsole{
				WriteFunc: func(cmd string) (int, error) {
					// 1014 bytes is the limit of the RCON library.
					if (len(cmd) > 1014) != tt.overLimit {
						t.Errorf("command has %d bytes, want over the limit %v", len(cmd), tt.overLimit)
					}
					return 0, tt.writeErr
				},
				ReadFunc: nil,
			}

			// When: the command is run
			_, err := tt.run(console)

			// Then: the error is returned, as an invalid argument only if the command is too long
			if !errors.Is(err, tt.writeErr) {
				t.Errorf("error = %v, want %v", err, tt.writeErr)
			}
			if errors.Is(err, ErrInvalidArgument) != tt.invalidArgument {
				t.Errorf("error = %v, want invalid argument %v", err, tt.invalidArgument)
			}
		})
	}
}
