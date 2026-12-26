package protocol

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	Model    = "azure-translator"
	maxBody  = 1 << 20
	maxItems = 1000
	maxUnits = 50000
)

var language = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8}){0,2}$`)

type Object = map[string]any

func Encode(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic("invalid internal response")
	}
	return b
}

// encoding/json silently replaces invalid surrogate escapes. Check them before
// decoding, including escaped keys and fields that will otherwise be ignored.
func validEscapes(b []byte) bool {
	for i := 0; i < len(b); i++ {
		if b[i] != '\\' {
			continue
		}
		i++
		if i >= len(b) {
			return false
		}
		if b[i] != 'u' {
			continue
		}
		if i+4 >= len(b) {
			return false
		}
		v, err := strconv.ParseUint(string(b[i+1:i+5]), 16, 16)
		if err != nil || v >= 0xdc00 && v <= 0xdfff {
			return false
		}
		i += 4
		if v >= 0xd800 && v <= 0xdbff {
			if i+6 >= len(b) || b[i+1] != '\\' || b[i+2] != 'u' {
				return false
			}
			low, err := strconv.ParseUint(string(b[i+3:i+7]), 16, 16)
			if err != nil || low < 0xdc00 || low > 0xdfff {
				return false
			}
			i += 6
		}
	}
	return true
}

func Decode(b []byte) (any, bool) {
	if !utf8.Valid(b) || !validEscapes(b) {
		return nil, false
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	budget := 100000
	v, ok := value(d, 0, &budget)
	if !ok {
		return nil, false
	}
	_, err := d.Token()
	return v, err == io.EOF
}

// Keep number spelling and reject duplicate keys at every level.
func value(d *json.Decoder, depth int, budget *int) (any, bool) {
	*budget--
	if depth > 64 || *budget < 0 {
		return nil, false
	}
	t, err := d.Token()
	if err != nil {
		return nil, false
	}
	switch t {
	case json.Delim('{'):
		obj := Object{}
		for d.More() {
			k, err := d.Token()
			key, ok := k.(string)
			if err != nil || !ok {
				return nil, false
			}
			if _, exists := obj[key]; exists {
				return nil, false
			}
			v, ok := value(d, depth+1, budget)
			if !ok {
				return nil, false
			}
			obj[key] = v
		}
		end, err := d.Token()
		return obj, err == nil && end == json.Delim('}')
	case json.Delim('['):
		var arr []any
		for d.More() {
			v, ok := value(d, depth+1, budget)
			if !ok {
				return nil, false
			}
			arr = append(arr, v)
		}
		end, err := d.Token()
		return arr, err == nil && end == json.Delim(']')
	default:
		if n, ok := t.(json.Number); ok {
			if _, err := n.Float64(); err != nil {
				return nil, false
			}
		}
		return t, true
	}
}

type Item struct {
	ID   any    `json:"id"`
	Text string `json:"text"`
}
type span struct{ index, start, end int }
type Batch struct {
	Source, Target string
	items          []Item
	Lines          []string
	spans          []span
}

func Parse(raw []byte) (*Batch, *Failure) {
	if len(raw) > maxBody {
		return nil, TooLarge()
	}
	v, valid := Decode(raw)
	box, ok := v.(Object)
	if !valid || !ok {
		return nil, Invalid("")
	}
	if box["model"] != Model {
		return nil, UnknownModel()
	}
	if s, exists := box["stream"]; exists && s != false {
		return nil, UnsupportedStream()
	}
	if n, exists := box["n"]; exists && n != json.Number("1") {
		return nil, Invalid("n")
	}
	for _, key := range []string{"tools", "tool_choice", "functions", "function_call", "response_format"} {
		if box[key] != nil {
			return nil, Invalid(key)
		}
	}
	messages, _ := box["messages"].([]any)
	var content string
	found := false
	for _, m := range messages {
		msg, _ := m.(Object)
		if msg["role"] == "system" {
			continue
		}
		if msg["role"] != "user" || found {
			return nil, Invalid("messages")
		}
		content, found = msg["content"].(string)
		if !found {
			return nil, Invalid("messages")
		}
	}
	if !found {
		return nil, Invalid("messages")
	}
	v, valid = Decode([]byte(content))
	payload, ok := v.(Object)
	if !valid || !ok || len(payload) != 3 || !hasKeys(payload, "source", "target", "items") {
		return nil, badPayload("messages")
	}
	b := new(Batch)
	b.Source, _ = payload["source"].(string)
	b.Target, _ = payload["target"].(string)
	if b.Source != "auto" && !language.MatchString(b.Source) {
		return nil, badLanguage("source")
	}
	if !language.MatchString(b.Target) {
		return nil, badLanguage("target")
	}
	items, _ := payload["items"].([]any)
	if len(items) == 0 {
		return nil, badPayload("items")
	}
	if len(items) > maxItems {
		return nil, TooLarge()
	}
	seen := map[any]bool{}
	units := 0
	for i, element := range items {
		key := fmt.Sprintf("items[%d]", i)
		row, _ := element.(Object)
		if len(row) != 2 || !hasKeys(row, "id", "text") {
			return nil, badPayload(key)
		}
		id := row["id"]
		switch x := id.(type) {
		case json.Number:
			n, err := x.Int64()
			if err != nil || n < -9007199254740991 || n > 9007199254740991 {
				return nil, badPayload(key + ".id")
			}
			id = n // Includes normalizing -0 to 0.
		case string:
			if Blank(x) {
				return nil, badPayload(key + ".id")
			}
		default:
			return nil, badPayload(key + ".id")
		}
		if seen[id] {
			return nil, Fail(400, "duplicate_id", "Duplicate item ID.", key+".id")
		}
		seen[id] = true
		text, ok := row["text"].(string)
		if !ok {
			return nil, badPayload(key + ".text")
		}
		for _, r := range text {
			units++
			if r > 0xffff {
				units++
			}
			if units > maxUnits {
				return nil, TooLarge()
			}
		}
		b.items = append(b.items, Item{id, text})
		for start := 0; start < len(text); {
			end := start + strings.IndexAny(text[start:], "\r\n")
			if end < start {
				end = len(text)
			}
			if !Blank(text[start:end]) {
				b.Lines = append(b.Lines, text[start:end])
				b.spans = append(b.spans, span{i, start, end})
				if len(b.Lines) > maxItems {
					return nil, TooLarge()
				}
			}
			start = end + 1
		}
	}
	return b, nil
}

// Python str.strip also treats U+001C through U+001F as whitespace.
func Blank(s string) bool {
	for _, r := range s {
		if !unicode.IsSpace(r) && (r < 0x1c || r > 0x1f) {
			return false
		}
	}
	return true
}
func hasKeys(o Object, keys ...string) bool {
	for _, k := range keys {
		if _, ok := o[k]; !ok {
			return false
		}
	}
	return true
}

// Spans refer only to nonblank lines. Copy gaps verbatim, including CRLF.
func (b *Batch) Restore(lines []string) []Item {
	out := append([]Item(nil), b.items...)
	j := 0
	for i, it := range b.items {
		var buf strings.Builder
		pos := 0
		for j < len(b.spans) && b.spans[j].index == i {
			s := b.spans[j]
			buf.WriteString(it.Text[pos:s.start])
			buf.WriteString(lines[j])
			pos = s.end
			j++
		}
		if pos != 0 {
			buf.WriteString(it.Text[pos:])
			out[i].Text = buf.String()
		}
	}
	return out
}

func ValidLanguage(code string) bool { return language.MatchString(code) }
