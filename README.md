# beetletype

A terminal typing speed test, inspired by [MonkeyType](https://monkeytype.com).

Built with Go using [Bubble Tea](https://github.com/charmbracelet/bubbletea) and [Lip Gloss](https://github.com/charmbracelet/lipgloss).

## Screenshot

```
  30s                                          0 wpm

      the  quick  brown  fox  jumped  over  the  lazy  dog

      which  probably  means  that  every  single  person

      start typing...
```

## Install

```sh
go install github.com/yourusername/beetletype@latest
```

Or build from source:

```sh
git clone https://github.com/yourusername/beetletype.git
cd beetletype
go build -o beetletype .
./beetletype
```

## Usage

1. Select duration with `Left`/`Right` arrow keys (15s, 30s, 60s)
2. Press `Enter` to see the words
3. Start typing -- the timer begins on first keypress
4. Press `Space` to move to the next word (even if incomplete)

## Controls

| Key | Action |
|---|---|
| `Left` / `Right` | Select duration |
| `Enter` | Confirm duration |
| `Space` | Next word |
| `Backspace` | Delete last character |
| `Ctrl+W` | Clear current word |
| `Tab` | Restart |
| `Esc` | Quit |

## Results

| Metric | Description |
|---|---|
| **wpm** | Net words per minute (gross WPM minus uncorrected errors) |
| **raw** | Gross WPM (all keystrokes / 5 / minutes) |
| **acc** | Accuracy (correct characters / total characters typed) |
| **time** | Test duration |
| **chars** | Total characters typed |

## License

MIT
