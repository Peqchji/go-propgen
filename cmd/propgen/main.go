package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/Peqchji/go-propgen/internal/parser"
)

func main() {
	pwd, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}

	filePath := flag.String("in", "application.yml", "Path to the input configuration file (yaml/json/env).")
	flag.Parse()

	target := filepath.Join(pwd, *filePath)
	data, err := os.ReadFile(target)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("Read %d bytes from %s\n", len(data), target)
	irNode, err := parser.ParseYAML(data)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("Parsed IR Node: %+v\n", irNode)
}
