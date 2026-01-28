# ZorkLM

An LLM plays Zork I. Uses a local LLM server (localhost:1234) to generate commands for the Z-machine interpreter.

## Commands

- `go build` - build
- `go run .` - run (requires zork1.zip and local LLM server)

## Libraries

- `charmbracelet/bubbletea` - TUI framework
- `charmbracelet/bubbles` - TUI components (viewport)
- `charmbracelet/lipgloss` - terminal styling
- `nickatsegment/zwilio/zmachine` - Z-machine interpreter
- `sashabaranov/go-openai` - OpenAI-compatible API client
