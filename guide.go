package spacecat

import (
	"embed"
	"fmt"
	"io"
	"strings"
)

// The guides teach an agent to make a page worth sharing. They ship in the
// binary and are read a topic at a time, so a task pays only for what it needs.
//
//go:embed guide/*.md
var guideFS embed.FS

func printGuide(out io.Writer, args []string) error {
	topic := "index"
	if len(args) > 0 {
		topic = args[0]
	}
	data, err := guideFS.ReadFile("guide/" + topic + ".md")
	if err != nil {
		entries, _ := guideFS.ReadDir("guide")
		var names []string
		for _, e := range entries {
			if n := strings.TrimSuffix(e.Name(), ".md"); n != "index" {
				names = append(names, n)
			}
		}
		return fmt.Errorf("no guide %q; topics: %s", topic, strings.Join(names, ", "))
	}
	_, err = out.Write(data)
	return err
}
