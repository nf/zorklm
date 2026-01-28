package main

import (
	"bufio"
	"bytes"
	"fmt"
	"os"

	"github.com/nickatsegment/zwilio/zmachine"
)

func main() {
	datBuf, err := os.ReadFile("zork1.zip")
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load zork1.zip: %s\n", err)
		os.Exit(1)
	}

	var zHeader zmachine.ZHeader
	zHeader.Read(datBuf)

	if zHeader.Version != 3 {
		fmt.Fprintf(os.Stderr, "Only Version 3 files supported; is %d\n", zHeader.Version)
		os.Exit(1)
	}

	zm := &zmachine.ZMachine{}
	zm.Initialize(datBuf, zHeader)

	reader := bufio.NewReader(os.Stdin)
	firstRun := true

	for !zm.Done() {
		stdout := bytes.Buffer{}
		zm.Stdout = &stdout

		if !firstRun {
			input, err := reader.ReadString('\n')
			if err != nil {
				break
			}
			zm.Stdin = bytes.NewBuffer([]byte(input))
		}
		firstRun = false

		zm.InterpretTillNextZRead()

		output := stdout.String()
		if output != "" {
			fmt.Print(output)
		}
	}
}
