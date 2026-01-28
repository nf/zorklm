# ZorkLM

An LLM plays Zork I. Watch as a local language model explores the Great Underground Empire, solves puzzles, and (probably) gets eaten by a grue.

## Requirements

- Go 1.21+
- A local LLM server running on `localhost:1234` (e.g., [LM Studio](https://lmstudio.ai/), [Ollama](https://ollama.ai/))
- `zork1.zip` - the Zork I game file (Z-machine format)

## Usage

```bash
go build
./zorklm
```

Use arrow keys or Page Up/Down to scroll through the game history. Press `q` to quit.

## Features

- Real-time TUI showing the LLM playing Zork
- Token usage stats displayed in header
- Automatic transcript saved to `transcript-YYYY-MM-DD-HHMMSS.md` on exit
- Support for models with `<think>` reasoning blocks

## How It Works

The program runs a Z-machine interpreter with Zork I, sends game output to the LLM, and feeds the LLM's commands back to the game. The system prompt instructs the model to respond with single valid Zork commands.

See this [example transcript](https://gist.github.com/nf/1ed2923cedf8ded47aa2335b6af13ad9) of a session that ended with the LLM getting stuck thinking.
