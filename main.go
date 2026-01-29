package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/reflow/wordwrap"
	"github.com/nickatsegment/zwilio/zmachine"
	"github.com/sashabaranov/go-openai"
)

var apiFlag = flag.String("api", "http://127.0.0.1:1234/v1", "HTTP base address for OpenAI-compatible API")

const prompt = `You are playing the text adventure game Zork I. 
You will receive the game's output and must respond with a single command to play the game.
Respond with ONLY the command, nothing else. No explanations, no quotes, just the command.
Examples of valid commands: look, go north, open mailbox, take lamp, inventory
Your goal is to explore, solve puzzles, and maximize your score.
`

var (
	gameOutputStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("252")).
			Margin(1, 0)
	commandStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("82")).
			Margin(1, 0)
	thinkingStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("250")).
			Background(lipgloss.Color("236")).
			Padding(0, 1).
			Margin(1, 2)
	errorStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("196")).
			Margin(1, 0)
	titleStyle = lipgloss.NewStyle().
			Background(lipgloss.Color("62")).
			Foreground(lipgloss.Color("230")).
			Padding(0, 1)
)

type model struct {
	viewport   viewport.Model
	content    *strings.Builder
	transcript *strings.Builder
	zm         *zmachine.ZMachine
	client     *openai.Client
	messages   *[]openai.ChatCompletionMessage
	firstRun   bool
	done       bool
	ready      bool
	err        error
	startTime  time.Time

	// LLM stats
	totalRequests    int
	totalTokens      int
	promptTokens     int
	completionTokens int
	modelName        string
}

type (
	tickMsg     struct{}
	gameStepMsg struct {
		output           string
		command          string
		thinking         string
		err              error
		done             bool
		promptTokens     int
		completionTokens int
		totalTokens      int
		modelName        string
	}
)

func escapeHTML(s string) string {
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

func initialModel() model {
	datBuf, err := os.ReadFile("zork1.zip")
	if err != nil {
		return model{err: fmt.Errorf("failed to load zork1.zip: %w", err)}
	}

	var zHeader zmachine.ZHeader
	zHeader.Read(datBuf)

	if zHeader.Version != 3 {
		return model{err: fmt.Errorf("only Version 3 files supported; is %d", zHeader.Version)}
	}

	zm := &zmachine.ZMachine{}
	zm.Initialize(datBuf, zHeader)

	config := openai.DefaultConfig("")
	config.BaseURL = *apiFlag
	client := openai.NewClientWithConfig(config)
	messages := []openai.ChatCompletionMessage{
		{
			Role:    openai.ChatMessageRoleSystem,
			Content: prompt,
		},
	}

	return model{
		content:    &strings.Builder{},
		transcript: &strings.Builder{},
		zm:         zm,
		client:     client,
		messages:   &messages,
		firstRun:   true,
		startTime:  time.Now(),
	}
}

func (m model) Init() tea.Cmd {
	return m.runGameStep
}

func (m model) runGameStep() tea.Msg {
	if m.zm == nil || m.zm.Done() {
		return gameStepMsg{done: true}
	}

	stdout := bytes.Buffer{}
	m.zm.Stdout = &stdout

	var command, thinking string
	var promptTokens, completionTokens, totalTokens int
	var modelName string

	if !m.firstRun {
		resp, err := m.client.CreateChatCompletion(
			context.Background(),
			openai.ChatCompletionRequest{
				Model:    openai.GPT4o,
				Messages: *m.messages,
			},
		)
		if err != nil {
			return gameStepMsg{err: fmt.Errorf("LLM error: %w", err)}
		}

		promptTokens = resp.Usage.PromptTokens
		completionTokens = resp.Usage.CompletionTokens
		totalTokens = resp.Usage.TotalTokens
		modelName = resp.Model

		rawContent := resp.Choices[0].Message.Content
		thoughts, cmd, ok := strings.Cut(rawContent, "\n</think>\n")
		if !ok {
			command = rawContent
		} else {
			thinking = thoughts
			command = cmd
		}

		command = strings.TrimSpace(command)
		command = strings.TrimSuffix(command, "\n```")

		*m.messages = append(*m.messages, openai.ChatCompletionMessage{
			Role:    openai.ChatMessageRoleAssistant,
			Content: command,
		})

		m.zm.Stdin = bytes.NewBuffer([]byte(command + "\n"))
	}

	m.zm.InterpretTillNextZRead()

	output := stdout.String()
	if output != "" {
		output = strings.TrimSuffix(output, ">")
		output = strings.TrimSpace(output)
		*m.messages = append(*m.messages, openai.ChatCompletionMessage{
			Role:    openai.ChatMessageRoleUser,
			Content: output,
		})
	}

	return gameStepMsg{
		output:           output,
		command:          command,
		thinking:         thinking,
		done:             m.zm.Done(),
		promptTokens:     promptTokens,
		completionTokens: completionTokens,
		totalTokens:      totalTokens,
		modelName:        modelName,
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		}

	case tea.WindowSizeMsg:
		headerHeight := 1
		footerHeight := 1
		if !m.ready {
			m.viewport = viewport.New(msg.Width, msg.Height-headerHeight-footerHeight)
			m.viewport.YPosition = headerHeight
			m.ready = true
		} else {
			m.viewport.Width = msg.Width
			m.viewport.Height = msg.Height - headerHeight - footerHeight
		}

	case gameStepMsg:
		if msg.err != nil {
			m.content.WriteString(errorStyle.Render(fmt.Sprintf("Error: %v", msg.err)))
			m.viewport.SetContent(m.content.String())
			m.done = true
			return m, nil
		}

		if msg.totalTokens > 0 {
			m.totalRequests++
			m.promptTokens += msg.promptTokens
			m.completionTokens += msg.completionTokens
			m.totalTokens += msg.totalTokens
			if msg.modelName != "" {
				m.modelName = msg.modelName
			}
		}

		if msg.thinking != "" {
			m.content.WriteString(thinkingStyle.Width(m.viewport.Width - 4).Render(msg.thinking))
			m.transcript.WriteString("<details>\n<summary>Thinking...</summary>\n\n" + escapeHTML(msg.thinking) + "\n</details>\n\n")
		}
		if msg.command != "" {
			m.content.WriteString(commandStyle.Width(m.viewport.Width).Render("> " + msg.command))
			m.transcript.WriteString("**> " + escapeHTML(msg.command) + "**\n\n")
		}
		if msg.output != "" {
			m.content.WriteString(gameOutputStyle.Width(m.viewport.Width).Render(msg.output))
			m.transcript.WriteString("```\n" + wordwrap.String(escapeHTML(msg.output), 80) + "\n```\n\n")
		}

		m.viewport.SetContent(m.content.String())
		m.viewport.GotoBottom()
		m.firstRun = false
		m.done = msg.done

		if !m.done {
			return m, m.runGameStep
		}
	}

	m.viewport, cmd = m.viewport.Update(msg)
	cmds = append(cmds, cmd)

	return m, tea.Batch(cmds...)
}

func (m model) View() string {
	if m.err != nil {
		return errorStyle.Render(fmt.Sprintf("Error: %v\n", m.err))
	}
	if !m.ready {
		return "Loading..."
	}

	stats := fmt.Sprintf("Model: %s | Requests: %d | Tokens: %d (prompt: %d, completion: %d)",
		m.modelName, m.totalRequests, m.totalTokens, m.promptTokens, m.completionTokens)
	if m.modelName == "" {
		stats = "Waiting for first LLM response..."
	}
	header := titleStyle.Render("ZorkLM - AI plays Zork I") + "  " +
		lipgloss.NewStyle().Foreground(lipgloss.Color("245")).Render(stats)
	footer := lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Render("↑/↓/pgup/pgdn: scroll • q: quit")

	return fmt.Sprintf("%s\n%s\n%s", header, m.viewport.View(), footer)
}

func main() {
	flag.Parse()

	m := initialModel()
	p := tea.NewProgram(m, tea.WithAltScreen())
	finalModel, err := p.Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if fm, ok := finalModel.(model); ok && fm.transcript.Len() > 0 {
		filename := fmt.Sprintf("transcript-%s.md", fm.startTime.Format("2006-01-02-150405"))
		duration := time.Since(fm.startTime).Round(time.Second)
		header := "# ZorkLM Transcript\n\n"
		stats := fmt.Sprintf("## Session Stats\n\n"+
			"- **Model:** %s\n"+
			"- **Duration:** %s\n"+
			"- **Requests:** %d\n"+
			"- **Total Tokens:** %d\n"+
			"- **Prompt Tokens:** %d\n"+
			"- **Completion Tokens:** %d\n\n"+
			"---\n\n",
			fm.modelName, duration, fm.totalRequests, fm.totalTokens, fm.promptTokens, fm.completionTokens)
		if err := os.WriteFile(filename, []byte(header+stats+fm.transcript.String()), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to write transcript: %v\n", err)
		}
	}
}
