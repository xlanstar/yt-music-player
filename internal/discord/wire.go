package discord

import (
	"context"
	"encoding/binary"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"time"
	"unicode/utf16"
)

// The opcodes of Discord's local RPC
// (https://docs.discord.com/developers/topics/rpc).
const (
	opHandshake uint32 = iota
	opFrame
	opClose
	opPing
	opPong
)

const (
	evtReady = "READY"
	evtError = "ERROR"
)

const (
	headerSize = 8
	// maxBody is Discord's own bound on a frame.
	maxBody = 64 << 10
	// Discord refuses a whole activity for one text out of these bounds, in
	// UTF-16 units, or for a longer URL.
	minText, maxText = 2, 128
	maxURL           = 256
)

var (
	errNotRunning = errors.New("discord: not running")
	errTooLong    = errors.New("discord: frame too long")
)

// conn is a connection to Discord: a socket, or a named pipe.
type conn interface {
	io.ReadWriteCloser
	SetDeadline(t time.Time) error
	SetWriteDeadline(t time.Time) error
}

// dialer connects to the Discord running, or fails with errNotRunning.
type dialer func(ctx context.Context) (conn, error)

type frame struct {
	op   uint32
	body []byte
}

// writeFrame writes the header and body at once: on a pipe, Discord takes
// each write as a message.
func writeFrame(w io.Writer, op uint32, body []byte) error {
	b := make([]byte, headerSize, headerSize+len(body))
	binary.LittleEndian.PutUint32(b, op)
	binary.LittleEndian.PutUint32(b[4:], uint32(len(body))) //nolint:gosec // our own frames, far under 4 GB
	_, err := w.Write(append(b, body...))
	return err
}

func readFrame(r io.Reader) (frame, error) {
	var header [headerSize]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return frame{}, err
	}
	size := binary.LittleEndian.Uint32(header[4:])
	if size > maxBody {
		return frame{}, errTooLong
	}
	f := frame{op: binary.LittleEndian.Uint32(header[:]), body: make([]byte, size)}
	_, err := io.ReadFull(r, f.body)
	return f, err
}

type handshake struct {
	Version  int    `json:"v"`
	ClientID string `json:"client_id"`
}

// greet introduces the application and waits until Discord is ready.
func greet(c conn, appID string) error {
	if err := c.SetDeadline(time.Now().Add(ioTimeout)); err != nil {
		return err
	}
	body, err := json.Marshal(handshake{Version: 1, ClientID: appID})
	if err != nil {
		return err
	}
	if err := writeFrame(c, opHandshake, body); err != nil {
		return err
	}
	for {
		f, err := readFrame(c)
		if err != nil {
			return err
		}
		switch f.op {
		case opClose:
			return refusal(f.body)
		case opFrame:
			switch r := parseReply(f.body); r.Evt {
			case evtReady:
				return c.SetDeadline(time.Time{})
			case evtError:
				return r.err()
			}
		}
	}
}

// problem is why Discord refused something.
type problem struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (p problem) err() error { return fmt.Errorf("discord: %s (%d)", p.Message, p.Code) }

// reply is what is read of Discord's answers and events; Data is a problem
// only when Evt is evtError.
type reply struct {
	Evt  string  `json:"evt"`
	Data problem `json:"data"`
}

func (r reply) err() error { return r.Data.err() }

// parseReply returns the zero reply for a body it cannot read: nothing to
// act on.
func parseReply(body []byte) reply {
	var r reply
	if json.Unmarshal(body, &r) != nil {
		return reply{}
	}
	return r
}

// refusal is the error of a close frame.
func refusal(body []byte) error {
	var p problem
	if err := json.Unmarshal(body, &p); err != nil {
		return fmt.Errorf("discord: closed: %w", err)
	}
	return p.err()
}

type command struct {
	Cmd   string      `json:"cmd"`
	Args  commandArgs `json:"args"`
	Nonce string      `json:"nonce"`
}

type commandArgs struct {
	PID int `json:"pid"`
	// Activity is left out to show nothing.
	Activity *activityJSON `json:"activity,omitzero"`
}

// Values of an activity's type and status_display_type
// (https://docs.discord.com/developers/events/gateway-events#activity-object).
const (
	typeListening  = 2
	displayDetails = 2 // the member list names the song, not the app
)

type activityJSON struct {
	Type       int         `json:"type"`
	Display    int         `json:"status_display_type"`
	Details    string      `json:"details"`
	DetailsURL string      `json:"details_url,omitzero"`
	State      string      `json:"state,omitzero"`
	Timestamps timesJSON   `json:"timestamps"`
	Assets     *assetsJSON `json:"assets,omitzero"`
}

// timesJSON is in Unix milliseconds; with both, Discord draws a progress
// bar and moves it by itself.
type timesJSON struct {
	Start int64 `json:"start"`
	End   int64 `json:"end,omitzero"`
}

type assetsJSON struct {
	LargeImage string `json:"large_image"`
	LargeText  string `json:"large_text,omitzero"`
}

// setActivity is the command that shows a, or nothing for nil.
func setActivity(a *Activity, nonce string) ([]byte, error) {
	cmd := command{Cmd: "SET_ACTIVITY", Args: commandArgs{PID: os.Getpid()}, Nonce: nonce}
	if a != nil {
		cmd.Args.Activity = a.json()
	}
	return json.Marshal(cmd)
}

func (a *Activity) json() *activityJSON {
	j := &activityJSON{
		Type: typeListening, Display: displayDetails,
		Details: fitText(a.Title), DetailsURL: fitURL(a.URL), State: fitText(a.Artist),
		Timestamps: timesJSON{Start: a.Start.UnixMilli()},
	}
	if a.Duration > 0 {
		j.Timestamps.End = a.Start.Add(a.Duration).UnixMilli()
	}
	if cover := fitURL(a.Cover); cover != "" {
		j.Assets = &assetsJSON{LargeImage: cover, LargeText: fitText(a.Album)}
	}
	return j
}

func fitURL(u string) string {
	if len(u) > maxURL {
		return ""
	}
	return u
}

// fitText brings s within Discord's bounds; "" stays, left out.
func fitText(s string) string {
	const ellipsis, blank = "…", "\u3164" // Discord trims spaces, not U+3164
	units, cut := 0, 0
	for i, r := range s {
		if units < maxText {
			cut = i // so far, it fits with the ellipsis
		}
		if units += utf16.RuneLen(r); units > maxText {
			return s[:cut] + ellipsis
		}
	}
	if s != "" && units < minText {
		return s + blank
	}
	return s
}
