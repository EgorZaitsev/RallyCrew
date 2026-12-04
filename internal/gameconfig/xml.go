// Package gameconfig enables DR2 telemetry while retaining other hardware settings.
package gameconfig

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type setting struct{ name, value string }

// XML token decoding establishes the element boundaries. Within each verified
// start tag, replace only the requested attribute values, retaining whitespace,
// quoting, entity references and third-party settings byte for byte.
var attribute = regexp.MustCompile(`([^\s=/>]+)\s*=\s*("[^"]*"|'[^']*')`)

func setAttributes(raw string, settings []setting) string {
	var out strings.Builder
	last := 0
	found := make(map[string]bool)
	for _, m := range attribute.FindAllStringSubmatchIndex(raw, -1) {
		key := raw[m[2]:m[3]]
		for _, s := range settings {
			if key == s.name {
				out.WriteString(raw[last : m[4]+1])
				out.WriteString(s.value)
				last = m[5] - 1
				found[key] = true
				break
			}
		}
	}
	tail := len(raw) - 1
	if raw[tail-1] == '/' {
		tail--
	}
	for tail > 0 && strings.ContainsRune(" \t\r\n", rune(raw[tail-1])) {
		tail--
	}
	out.WriteString(raw[last:tail])
	for _, s := range settings {
		if !found[s.name] {
			fmt.Fprintf(&out, " %s=\"%s\"", s.name, s.value)
		}
	}
	out.WriteString(raw[tail:])
	return out.String()
}

func udpXML(input []byte, port string) ([]byte, error) {
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n == 0 {
		return nil, errors.New("укажите локальный UDP-порт от 1 до 65535")
	}
	settings := []setting{{"enabled", "true"}, {"extradata", "3"}, {"ip", "127.0.0.1"}, {"port", strconv.FormatUint(n, 10)}, {"delay", "1"}}
	bom := []byte{0xef, 0xbb, 0xbf}
	src := bytes.TrimPrefix(input, bom)
	d := xml.NewDecoder(bytes.NewReader(src))
	type edit struct {
		from, to    int
		replacement string
	}
	var edits []edit
	var path []xml.Name
	const root = "hardware_settings_config"
	motion := []xml.Name{{Local: root}, {Local: "motion_platform"}}
	udp := append(slices.Clone(motion), xml.Name{Local: "udp"})
	roots, parents, children := 0, 0, 0
	for {
		start := int(d.InputOffset())
		token, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("не удалось прочитать XML игры: %w", err)
		}
		end := int(d.InputOffset())
		switch v := token.(type) {
		case xml.StartElement:
			if len(path) == 0 {
				roots++
				if roots != 1 || v.Name != motion[0] {
					return nil, errors.New("неожиданный корневой элемент конфигурации DR2")
				}
			}
			path = append(path, v.Name)
			isParent, isUDP := slices.Equal(path, motion), slices.Equal(path, udp)
			if !isParent && !isUDP {
				continue
			}
			chosen := settings
			if isParent {
				parents++
				chosen = nil // This switch is optional in DR2's motion_platform.
			} else {
				children++
			}
			seen := map[xml.Name]bool{}
			for _, a := range v.Attr {
				if seen[a.Name] {
					return nil, errors.New("повторяющийся атрибут в настройках телеметрии")
				}
				seen[a.Name] = true
				if isParent && a.Name == (xml.Name{Local: "enabled"}) {
					chosen = settings[:1]
				}
			}
			raw := string(src[start:end])
			if len(chosen) > 0 {
				raw = setAttributes(raw, chosen)
			}
			edits = append(edits, edit{start, end, raw})
		case xml.EndElement:
			if slices.Equal(path, motion) && children == 0 {
				newUDP := setAttributes("<udp />", settings)
				if start == end { // encoding/xml emits a synthetic end for <motion_platform/>.
					parent := &edits[len(edits)-1]
					parent.replacement = strings.TrimSuffix(parent.replacement, "/>") + ">" + newUDP + "</motion_platform>"
				} else {
					edits = append(edits, edit{start, start, newUDP})
				}
			}
			path = path[:len(path)-1]
		case xml.CharData:
			if len(path) == 0 && len(bytes.TrimSpace(v)) != 0 {
				return nil, errors.New("посторонний текст вне корня XML")
			}
		}
	}
	if parents != 1 || children > 1 {
		return nil, errors.New("ожидалась одна секция motion_platform и не более одного вложенного udp; проверьте XML игры вручную")
	}
	var out bytes.Buffer
	if len(src) != len(input) {
		out.Write(bom)
	}
	last := 0
	for _, e := range edits {
		out.Write(src[last:e.from])
		out.WriteString(e.replacement)
		last = e.to
	}
	out.Write(src[last:])
	return out.Bytes(), nil
}
