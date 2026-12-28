package input

import (
	"encoding/base64"
	"image"
	"strconv"
	"strings"

	"github.com/lotekrelay/matrix/style"
)

// parseOSC parses a reply that is an OSC string, which begins with a number and a semicolon and has no control
// characters. If it is something else, Alt+] was pressed and the rest is typed.
func parseOSC(b []byte) (any, int) {
	limit := maxString
	if strings.HasPrefix(string(b[2:min(len(b), 5)]), "52;") {
		limit = maxClipboard
	}
	inNumber := true
	for i := 2; i < len(b); i++ {
		c := b[i]
		switch {
		case c == '\a':
			return oscReply(string(b[2:i])), i + 1
		case c == esc:
			if i+1 == len(b) {
				return nil, 0
			}
			if b[i+1] == '\\' {
				return oscReply(string(b[2:i])), i + 2
			}
			if inNumber {
				return altKey(']')
			}
			return nil, i
		case inNumber && c >= '0' && c <= '9':
		case inNumber && c == ';' && i > 2:
			inNumber = false
		case inNumber || c < 0x20 || c == 0x7f:
			return altKey(']')
		}
		if i >= limit {
			return overflow{skipOSC}, i
		}
	}
	return nil, 0
}

// parseString parses a reply that is a DCS or an APC string. The one begins with a parameter or an intermediate byte,
// the other with a G and pairs of keys and values. If it is something else, Alt and a letter were pressed and the rest
// is typed.
func parseString(b []byte) (any, int) {
	apc := b[1] == '_'
	inPairs := apc
	for i := 2; i < len(b); i++ {
		c := b[i]
		typed := c < 0x20 || c == 0x7f
		switch {
		case c == esc:
			switch {
			case i+1 == len(b):
				return nil, 0
			case b[i+1] == '\\' && apc:
				return apcReply(string(b[2:i])), i + 2
			case b[i+1] == '\\':
				return dcsReply(string(b[2:i])), i + 2
			case i == 2:
				return altKey(b[1])
			}
			return nil, i
		case typed:
		case i == 2 && apc:
			typed = c != 'G'
		case i == 2:
			typed = c > 0x3f
		case inPairs && c == ';':
			inPairs = false
		case inPairs:
			typed = !isPairByte(c)
		}
		if typed {
			return altKey(b[1])
		}
		if i >= maxString {
			return overflow{skipString}, i
		}
	}
	return nil, 0
}

func isPairByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '=' || c == ',' || c == '-'
}

func oscReply(payload string) any {
	number, body, _ := strings.Cut(payload, ";")
	switch number {
	case "10":
		if c, ok := parseColor(body); ok {
			return ForegroundColor{Color: c}
		}
	case "11":
		if c, ok := parseColor(body); ok {
			return BackgroundColor{Color: c}
		}
	case "12":
		if c, ok := parseColor(body); ok {
			return CursorColor{Color: c}
		}
	case "52":
		if selection, data, ok := strings.Cut(body, ";"); ok {
			return parseClipboard(selection, data)
		}
	}
	return nil
}

func parseClipboard(selection, data string) any {
	// Not every terminal pads the end. A question mark, which is the query sent back, does not decode.
	text, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(strings.TrimSpace(data), "="))
	if err != nil {
		return nil
	}
	return Clipboard{
		Text:    string(text),
		Primary: strings.Contains(selection, "p") && !strings.Contains(selection, "c"),
	}
}

func dcsReply(payload string) any {
	text, ok := strings.CutPrefix(payload, ">|")
	text = strings.TrimSpace(text)
	if !ok || text == "" {
		return nil
	}
	name := TerminalName{Text: text, Name: text}
	if i := strings.LastIndexAny(text, "( "); i > 0 {
		version := strings.TrimSuffix(text[i+1:], ")")
		if strings.ContainsAny(version, "0123456789") {
			name.Name, name.Version = strings.TrimSpace(text[:i]), version
		}
	}
	return name
}

func apcReply(payload string) any {
	body, ok := strings.CutPrefix(payload, "G")
	if !ok {
		return nil
	}
	pairs, msg, _ := strings.Cut(body, ";")
	reply := GraphicsReply{OK: msg == "OK", Message: msg}
	for pair := range strings.SplitSeq(pairs, ",") {
		name, value, _ := strings.Cut(pair, "=")
		id, err := strconv.ParseUint(value, 10, 32)
		if err != nil {
			continue
		}
		switch name {
		case "i":
			reply.Image = uint32(id)
		case "p":
			reply.Placement = uint32(id)
		}
	}
	return reply
}

// parsePrivateReply returns what a control sequence with a question mark ahead of its parameters means.
func parsePrivateReply(params string, final byte) any {
	switch final {
	case 'c':
		return parseAttributes(params)
	case 'y':
		body, ok := strings.CutSuffix(params, "$")
		if v, valid := numbers(body, 2); ok && valid && v[1] >= int(ModeUnknown) && v[1] <= int(ModeNeverSet) {
			return ModeReport{Mode: v[0], Status: ModeStatus(v[1])}
		}
	case 'n':
		switch params {
		case "997;1":
			return ColorScheme{Scheme: style.Dark}
		case "997;2":
			return ColorScheme{Scheme: style.Light}
		}
	case 'u':
		if flags, err := strconv.Atoi(params); err == nil {
			return KeyboardFlags{Flags: flags}
		}
	case 'R':
		if pos, ok := parseCursor(params); ok {
			return pos
		}
	}
	return nil
}

func parseAttributes(params string) any {
	level, rest, _ := strings.Cut(params, ";")
	n, err := strconv.Atoi(level)
	if err != nil {
		return nil
	}
	attrs := DeviceAttributes{Level: n}
	for part := range strings.SplitSeq(rest, ";") {
		if v, err := strconv.Atoi(part); err == nil {
			attrs.Features = append(attrs.Features, v)
		}
	}
	return attrs
}

func parseCellSize(params string) any {
	v, ok := numbers(params, 2)
	if !ok || v[0] <= 0 || v[1] <= 0 {
		return nil
	}
	return CellSize{Pixels: image.Pt(v[1], v[0])}
}

// parseCursor parses "row;column".
func parseCursor(params string) (pos CursorPosition, ok bool) {
	v, ok := numbers(params, 2)
	if !ok || v[0] <= 0 || v[1] <= 0 {
		return pos, false
	}
	pos.X, pos.Y = v[1]-1, v[0]-1
	return pos, true
}

// parseColor reads a color in one of the notations of X11 that terminals reply with: rgb:RRRR/GGGG/BBBB, or rgba: with
// a fourth channel, or #RRGGBB, each with one to four digits per channel.
func parseColor(s string) (style.Color, bool) {
	s = strings.TrimSpace(s)
	var channels []string
	if hex, ok := strings.CutPrefix(s, "#"); ok {
		n := len(hex) / 3
		if n == 0 || len(hex)%3 != 0 {
			return style.NoColor, false
		}
		channels = []string{hex[:n], hex[n : 2*n], hex[2*n:]}
	} else {
		space, values, _ := strings.Cut(s, ":")
		if !strings.EqualFold(space, "rgb") && !strings.EqualFold(space, "rgba") {
			return style.NoColor, false
		}
		channels = strings.Split(values, "/")
		if len(channels) < 3 {
			return style.NoColor, false
		}
	}
	var rgb [3]uint8
	for i := range rgb {
		v, ok := parseChannel(channels[i])
		if !ok {
			return style.NoColor, false
		}
		rgb[i] = v
	}
	return style.RGB(rgb[0], rgb[1], rgb[2]), true
}

// parseChannel reads a channel of one to four hexadecimal digits.
func parseChannel(s string) (uint8, bool) {
	if s == "" || len(s) > 4 {
		return 0, false
	}
	v, err := strconv.ParseUint(s, 16, 16)
	if err != nil {
		return 0, false
	}
	largest := uint64(1)<<(4*len(s)) - 1
	return uint8((v*255 + largest/2) / largest), true
}
