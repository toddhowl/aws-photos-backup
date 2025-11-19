package main

import (
	"fmt"
	"io/ioutil"
	"os"

	"gopkg.in/yaml.v3"
)

func main() {
	path := "config.yaml"
	if len(os.Args) > 1 {
		path = os.Args[1]
	}

	b, err := ioutil.ReadFile(path)
	if err != nil {
		// config not found or unreadable: exit silently
		os.Exit(0)
	}

	var cfg map[string]interface{}
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		// parse error: exit silently
		os.Exit(0)
	}

	if v, ok := cfg["photos_library_path"]; ok {
		if s, ok := v.(string); ok {
			fmt.Print(s)
			return
		}
	}

	// nothing to print
}
