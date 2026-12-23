package rcon

import (
	"errors"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"

	"github.com/james4k/rcon"
)

const (
	// maxPacketLength is the length at which Minecraft splits a response into packets.
	maxPacketLength = 4096
	// endMarkerCommand is a command that does not exist, so it changes nothing and its response is short.
	endMarkerCommand = "mcing-end-of-response"
)

// Console is an interface for RCON client.
type Console interface {
	Write(cmd string) (int, error)
	Read() (string, int, error)
}

// NewConn creates a new RCON connection.
func NewConn(hostPort, password string) (*rcon.RemoteConsole, error) {
	remoteConsole, err := rcon.Dial(hostPort, password)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to rcon server: %w", err)
	}
	return remoteConsole, nil
}

// edit from https://github.com/itzg/rcon-cli/blob/43ccb0311317dba9a99dd4836e4a274fbf993492/cli/entry.go#L98-L123

func exec(remoteConsole Console, command ...string) (string, error) {
	defer lock(remoteConsole)()
	preparedCmd := strings.Join(command, " ")
	reqID, err := remoteConsole.Write(preparedCmd)
	if err != nil {
		return "", err
	}

	return readResponse(remoteConsole, reqID)
}

// readResponse reads all packets of the response to the request reqID.
//
// Nothing marks the last packet, and a response whose length is a multiple of maxPacketLength
// ends with a full one. So after the first full packet it sends endMarkerCommand and reads until the response to that.
// The marker must not be sent earlier: Minecraft closes the connection
// if it receives two requests in one read, and it does not read while it sends a response.
func readResponse(remoteConsole Console, reqID int) (string, error) {
	var resp strings.Builder
	markerID := 0
	marked := false
	for {
		packet, id, err := remoteConsole.Read()
		if err != nil {
			return "", fmt.Errorf("failed to read command: %w", err)
		}
		if marked && id == markerID {
			return resp.String(), nil
		}
		if id != reqID {
			// More responses may be left, which the next commands would read.
			markBroken(remoteConsole)
			return "", fmt.Errorf("weird. this response is for another request. message: %s", packet)
		}
		resp.WriteString(packet)
		if marked {
			continue
		}
		if len(packet) < maxPacketLength {
			return resp.String(), nil
		}
		markerID, err = remoteConsole.Write(endMarkerCommand)
		if err != nil {
			return "", fmt.Errorf("failed to send the end marker: %w", err)
		}
		marked = true
	}
}

// Reload reloads the server.
func Reload(remoteConsole Console) error {
	_, err := exec(remoteConsole, "reload")
	if err != nil {
		return err
	}
	return nil
}

// WhitelistSwitch switches the whitelist on/off.
func WhitelistSwitch(remoteConsole Console, enabled bool) error {
	arg := "on"
	if !enabled {
		arg = "off"
	}
	_, err := exec(remoteConsole, "whitelist", arg)
	return err
}

// Whitelist adds or removes users from the whitelist.
func Whitelist(remoteConsole Console, action string, users []string) error {
	if action != "add" && action != "remove" {
		return fmt.Errorf("action must be add or remove. action: %s", action)
	}
	for _, user := range users {
		_, err := exec(remoteConsole, "whitelist", action, user)
		if err != nil {
			return err
		}
	}
	return nil
}

// ListWhitelist lists whitelisted users.
func ListWhitelist(remoteConsole Console) ([]string, error) {
	// There are 2 whitelisted players: hoge, fuga
	liststr, err := exec(remoteConsole, "whitelist", "list")
	if err != nil {
		return nil, err
	}
	_, usertxt, ok := strings.Cut(liststr, ":")
	if !ok {
		return []string{}, nil
	}
	usertxt = strings.TrimSpace(usertxt)
	if usertxt == "" {
		return []string{}, nil
	}
	users := strings.Split(usertxt, ",")
	for i := range users {
		users[i] = strings.TrimSpace(users[i])
	}
	return users, nil
}

// Op adds users to the op list.
func Op(remoteConsole Console, users []string) error {
	var errUsers []string
	for _, user := range users {
		out, err := exec(remoteConsole, "op", user)
		if err != nil {
			return err
		}
		if out == "That player does not exist" {
			errUsers = append(errUsers, user)
		}
	}
	if len(errUsers) > 0 {
		return fmt.Errorf("failed to add some users as operator users: %s", strings.Join(errUsers, ","))
	}
	return nil
}

// Deop removes users from the op list.
func Deop(remoteConsole Console, users []string) error {
	for _, user := range users {
		_, err := exec(remoteConsole, "deop", user)
		if err != nil {
			return err
		}
	}
	return nil
}

// SaveOff disables the server auto-save.
func SaveOff(remoteConsole Console) error {
	_, err := exec(remoteConsole, "save-off")
	return err
}

// SaveAllFlush saves the server to disk.
func SaveAllFlush(remoteConsole Console) error {
	_, err := exec(remoteConsole, "save-all", "flush")
	return err
}

// SaveOn enables the server auto-save.
func SaveOn(remoteConsole Console) error {
	_, err := exec(remoteConsole, "save-on")
	return err
}

// Stop stops the server and waits until the server closes the rcon connection.
// The server closes it at the end of its shutdown, after it has saved the world.
// A read error other than a timeout is treated as the closed connection.
// It keeps a SyncConsole locked until then, because no command can run after "stop".
func Stop(remoteConsole Console) error {
	defer lock(remoteConsole)()
	if _, err := remoteConsole.Write("stop"); err != nil {
		return fmt.Errorf("failed to send stop: %w", err)
	}
	for {
		_, _, err := remoteConsole.Read()
		if err == nil {
			// The response to "stop" or a late one. Keep reading until the connection is closed.
			continue
		}
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			continue
		}
		return nil
	}
}

// PlayerList is the result of the `list` command.
type PlayerList struct {
	// Online is the number of players online.
	Online int32
	// Max is the maximum number of players.
	Max int32
	// Players is the names of the players online.
	Players []string
}

var (
	// listPattern matches the output of `list`, for example
	// "There are 1 of a max of 20 players online: alice" (1.16 and later),
	// "There are 1 of a max 20 players online: alice" (1.13 to 1.15) or
	// "There are 1/20 players online:alice" (earlier versions).
	listPattern = regexp.MustCompile(
		`(?s)There are (\d+)\s*(?:/|of a max(?: of)?)\s*(\d+) players online:?(.*)`,
	)
	// formatCodePattern matches the formatting codes that some servers add to the output.
	formatCodePattern = regexp.MustCompile(`§.`)
)

// ListPlayers returns the players online.
func ListPlayers(remoteConsole Console) (PlayerList, error) {
	out, err := exec(remoteConsole, "list")
	if err != nil {
		return PlayerList{}, err
	}
	return parseList(out)
}

func parseList(out string) (PlayerList, error) {
	m := listPattern.FindStringSubmatch(formatCodePattern.ReplaceAllString(out, ""))
	if m == nil {
		return PlayerList{}, fmt.Errorf("unexpected output of list: %q", out)
	}
	online, err := strconv.ParseInt(m[1], 10, 32)
	if err != nil {
		return PlayerList{}, fmt.Errorf("failed to parse the number of players: %w", err)
	}
	maxPlayers, err := strconv.ParseInt(m[2], 10, 32)
	if err != nil {
		return PlayerList{}, fmt.Errorf("failed to parse the maximum number of players: %w", err)
	}
	// Do not allocate by the number in the output, which the server controls.
	players := []string{}
	for name := range strings.FieldsFuncSeq(m[3], func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r'
	}) {
		if name = strings.TrimSpace(name); name != "" {
			players = append(players, name)
		}
	}
	return PlayerList{
		Online:  int32(online),
		Max:     int32(maxPlayers),
		Players: players,
	}, nil
}
