package main

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/nickatsegment/zwilio/zmachine"
	"github.com/sashabaranov/go-openai"
)

const prompt = `You are playing the text adventure game Zork I. 
You will receive the game's output and must respond with a single command to play the game.
Respond with ONLY the command, nothing else. No explanations, no quotes, just the command.
Examples of valid commands: look, go north, open mailbox, take lamp, inventory
Your goal is to explore, solve puzzles, and maximize your score.
`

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

	config := openai.DefaultConfig("")
	config.BaseURL = "http://127.0.0.1:1234/v1"
	client := openai.NewClientWithConfig(config)
	messages := []openai.ChatCompletionMessage{
		{
			Role:    openai.ChatMessageRoleSystem,
			Content: prompt,
		},
	}

	firstRun := true
	for !zm.Done() {
		stdout := bytes.Buffer{}
		zm.Stdout = &stdout

		if !firstRun {
			resp, err := client.CreateChatCompletion(
				context.Background(),
				openai.ChatCompletionRequest{
					Model:    openai.GPT4o,
					Messages: messages,
				},
			)
			if err != nil {
				fmt.Fprintf(os.Stderr, "OpenAI error: %v\n", err)
				os.Exit(1)
			}

			thoughts, command, ok := strings.Cut(resp.Choices[0].Message.Content, "\n</think>\n")
			if !ok {
				log.Println("No </think> found in LLM output, command may be suspect.")
				command = thoughts
			} else {
				log.Printf("LLM thoughts: %s", thoughts)
			}
			command = strings.TrimSpace(command)

			fmt.Printf("> %s\n", command)

			messages = append(messages, openai.ChatCompletionMessage{
				Role:    openai.ChatMessageRoleAssistant,
				Content: command,
			})

			zm.Stdin = bytes.NewBuffer([]byte(command + "\n"))
		}
		firstRun = false

		zm.InterpretTillNextZRead()

		output := stdout.String()
		if output != "" {
			fmt.Print(output)
			messages = append(messages, openai.ChatCompletionMessage{
				Role:    openai.ChatMessageRoleUser,
				Content: output,
			})
		}
	}
}
