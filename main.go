package main

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"time"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// -- states --

type state int

const (
	stateReady   state = iota // picking duration
	stateWaiting              // words shown, waiting for first keypress
	stateTyping               // timer running
	stateDone                 // results
)

// -- model --

type model struct {
	easyPool []string
	hardPool []string
	words    []string
	input    [][]rune
	wordIdx  int
	state    state
	duration time.Duration
	isHard   bool
	focusRow int // 0: duration, 1: mode
	start    time.Time
	elapsed  time.Duration
	width    int
	height   int

	keyStats          map[rune]keyAccuracy
	totalKeypresses   int
	correctKeypresses int
	keypressTimes     []time.Time
	rollingWPM        []float64
}

type keyAccuracy struct {
	total   int
	correct int
}

func newModel() model {
	easy, hard := loadWords()
	words := pickWords(easy, hard, 300, false)
	return model{
		easyPool: easy,
		hardPool: hard,
		words:    words,
		input:    make([][]rune, len(words)),
		duration: 30 * time.Second,
		isHard:   false,
		width:    80,
		height:   24,
		keyStats: make(map[rune]keyAccuracy),
	}
}

func (m model) restart() model {
	words := pickWords(m.easyPool, m.hardPool, 300, m.isHard)
	return model{
		easyPool: m.easyPool,
		hardPool: m.hardPool,
		words:    words,
		input:    make([][]rune, len(words)),
		duration: m.duration,
		isHard:   m.isHard,
		width:    m.width,
		height:   m.height,
		state:    stateReady,
		keyStats: make(map[rune]keyAccuracy),
	}
}

// -- metrics --

func (m model) correctChars() int {
	count := 0
	for w, word := range m.words {
		for c, ch := range []rune(word) {
			if c < len(m.input[w]) && m.input[w][c] == ch {
				count++
			}
		}
	}
	return count
}

func (m model) totalCharsTyped() int {
	count := m.wordIdx // spaces
	for _, inp := range m.input {
		count += len(inp)
	}
	return count
}

func (m model) grossWPM() float64 {
	mins := m.elapsed.Minutes()
	if mins == 0 {
		return 0
	}
	return float64(m.totalCharsTyped()) / 5.0 / mins
}

func (m model) uncorrectedErrors() int {
	errors := 0
	for w := 0; w <= m.wordIdx && w < len(m.words); w++ {
		word := []rune(m.words[w])
		inp := m.input[w]
		for c := range inp {
			if c >= len(word) || inp[c] != word[c] {
				errors++
			}
		}
		// count untyped characters in past words as errors
		if w < m.wordIdx && len(inp) < len(word) {
			errors += len(word) - len(inp)
		}
	}
	return errors
}

func (m model) netWPM() float64 {
	mins := m.elapsed.Minutes()
	if mins == 0 {
		return 0
	}
	net := m.grossWPM() - float64(m.uncorrectedErrors())/mins
	if net < 0 {
		net = 0
	}
	return net
}

func (m model) accuracy() float64 {
	if m.totalKeypresses > 0 {
		return float64(m.correctKeypresses) / float64(m.totalKeypresses) * 100
	}
	total := m.totalCharsTyped()
	if total == 0 {
		return 100
	}
	return float64(m.correctChars()) / float64(total-m.wordIdx) * 100
}

// -- styles --

var (
	styleCorrect = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	styleWrong   = lipgloss.NewStyle().Foreground(lipgloss.Color("1")).Bold(true)
	styleExtra   = lipgloss.NewStyle().Foreground(lipgloss.Color("1")).Strikethrough(true)
	styleCursor  = lipgloss.NewStyle().Background(lipgloss.Color("7")).Foreground(lipgloss.Color("0"))
	styleUntyped = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	styleTimer   = lipgloss.NewStyle().Foreground(lipgloss.Color("3")).Bold(true)
	styleWPM     = lipgloss.NewStyle().Foreground(lipgloss.Color("6")).Bold(true)
	styleTitle   = lipgloss.NewStyle().Foreground(lipgloss.Color("5")).Bold(true)
	styleDim     = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	styleResult  = lipgloss.NewStyle().Foreground(lipgloss.Color("4")).Bold(true)
	styleSel     = lipgloss.NewStyle().Foreground(lipgloss.Color("3")).Bold(true)
	styleUnsel   = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	styleMode    = lipgloss.NewStyle().Foreground(lipgloss.Color("5"))
	styleBar     = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	styleBarBg   = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	stylePanel   = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("2")).Padding(0, 1)
	styleChartPt = lipgloss.NewStyle().Foreground(lipgloss.Color("2")).Bold(true)
)

// -- tick --

type tickMsg time.Time

func tickCmd() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

// -- tea interface --

func (m model) Init() tea.Cmd {
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tickMsg:
		if m.state == stateTyping {
			m.elapsed = time.Since(m.start)
			if m.elapsed >= m.duration {
				m.elapsed = m.duration
				m.state = stateDone
				return m, nil
			}
			return m, tickCmd()
		}
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// global keys
	switch msg.Type {
	case tea.KeyCtrlC:
		return m, tea.Quit
	case tea.KeyEsc:
		if m.state != stateReady {
			m = m.restart()
			return m, nil
		}
		return m, tea.Quit
	}

	switch m.state {
	case stateReady:
		return m.handleReadyKey(msg)
	case stateWaiting:
		return m.handleWaitingKey(msg)
	case stateTyping:
		return m.handleTypingKey(msg)
	case stateDone:
		return m.handleDoneKey(msg)
	}
	return m, nil
}

func (m *model) adjustSelection(dir int) {
	if m.focusRow == 0 {
		m.duration = cycleDuration(m.duration, dir)
	} else {
		wantHard := dir > 0
		if m.isHard != wantHard {
			m.isHard = wantHard
			m.words = pickWords(m.easyPool, m.hardPool, 300, m.isHard)
			m.input = make([][]rune, len(m.words))
		}
	}
}

func (m model) handleReadyKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyTab:
		m = m.restart()
		return m, nil

	case tea.KeyLeft:
		m.adjustSelection(-1)
		return m, nil

	case tea.KeyRight:
		m.adjustSelection(1)
		return m, nil

	case tea.KeyUp:
		m.focusRow = 0
		return m, nil

	case tea.KeyDown:
		m.focusRow = 1
		return m, nil

	case tea.KeyRunes:
		if len(msg.Runes) == 1 {
			switch msg.Runes[0] {
			case 'j':
				m.focusRow = 1
			case 'k':
				m.focusRow = 0
			case 'h':
				m.adjustSelection(-1)
			case 'l':
				m.adjustSelection(1)
			}
			return m, nil
		}

	case tea.KeyEnter:
		m.state = stateWaiting
		return m, nil
	}
	return m, nil
}

func (m model) handleWaitingKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyTab:
		m = m.restart()
		return m, nil

	case tea.KeyRunes:
		// first keypress starts the timer
		m.state = stateTyping
		m.start = time.Now()
		ch := msg.Runes[0]
		m.typeRune(ch, m.start)
		return m, tickCmd()
	}
	return m, nil
}

func cycleDuration(current time.Duration, dir int) time.Duration {
	durations := []time.Duration{15 * time.Second, 30 * time.Second, 60 * time.Second}
	cur := 1
	for i, d := range durations {
		if d == current {
			cur = i
			break
		}
	}
	return durations[max(0, min(cur+dir, len(durations)-1))]
}

func (m model) handleTypingKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyTab:
		m = m.restart()
		return m, nil

	case tea.KeyBackspace:
		inp := m.input[m.wordIdx]
		if len(inp) > 0 {
			m.input[m.wordIdx] = inp[:len(inp)-1]
		}
		return m, nil

	case tea.KeyCtrlW:
		m.input[m.wordIdx] = nil
		return m, nil

	case tea.KeySpace:
		if m.wordIdx < len(m.words)-1 {
			m.wordIdx++
		}
		return m, nil

	case tea.KeyRunes:
		ch := msg.Runes[0]
		m.typeRune(ch, time.Now())
		return m, nil
	}
	return m, nil
}

func (m *model) typeRune(ch rune, t time.Time) {
	word := []rune(m.words[m.wordIdx])
	inp := m.input[m.wordIdx]
	if len(inp) >= len(word)+5 {
		return
	}

	correct := len(inp) < len(word) && ch == word[len(inp)]
	m.recordKeypress(ch, correct, t)
	m.input[m.wordIdx] = append(inp, ch)
}

func (m *model) recordKeypress(ch rune, correct bool, t time.Time) {
	m.totalKeypresses++
	if correct {
		m.correctKeypresses++
	}
	s := m.keyStats[ch]
	s.total++
	if correct {
		s.correct++
	}
	m.keyStats[ch] = s
	m.keypressTimes = append(m.keypressTimes, t)
	m.rollingWPM = append(m.rollingWPM, m.computeRollingWPM(len(m.keypressTimes)-1))
}

func (m model) computeRollingWPM(idx int) float64 {
	if idx < 0 || idx >= len(m.keypressTimes) {
		return 0
	}
	start := max(0, idx-9)
	keys := idx - start + 1
	if keys <= 1 {
		return 0
	}
	delta := m.keypressTimes[idx].Sub(m.keypressTimes[start]).Minutes()
	if delta <= 0 {
		return 0
	}
	return float64(keys) / 5.0 / delta
}

func (m model) handleDoneKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyTab:
		m = m.restart()
		return m, nil
	}
	return m, nil
}

// -- view --

func (m model) View() string {
	switch m.state {
	case stateReady:
		return m.viewReady()
	case stateWaiting:
		return m.viewWaiting()
	case stateTyping:
		return m.viewTyping()
	case stateDone:
		return m.viewDone()
	}
	return ""
}

func (m model) viewReady() string {
	var b strings.Builder

	pad := max(m.height/2-6, 1)
	b.WriteString(strings.Repeat("\n", pad))

	title := styleTitle.Render("  beetletype")
	b.WriteString(center(title, m.width) + "\n\n\n")

	// duration selector
	durations := []time.Duration{15 * time.Second, 30 * time.Second, 60 * time.Second}
	var parts []string
	for _, d := range durations {
		label := fmt.Sprintf("%d", int(d.Seconds()))
		if d == m.duration {
			if m.focusRow == 0 {
				parts = append(parts, styleSel.Render(fmt.Sprintf("[ %s ]", label)))
			} else {
				parts = append(parts, styleResult.Render(fmt.Sprintf("  %s  ", label)))
			}
		} else {
			parts = append(parts, styleUnsel.Render(fmt.Sprintf("  %s  ", label)))
		}
	}
	selector := fmt.Sprintf("duration  ·  %s", strings.Join(parts, "   "))

	// difficulty selector
	var normStr, hardStr string
	if !m.isHard {
		if m.focusRow == 1 {
			normStr = styleSel.Render("[ normal ]")
		} else {
			normStr = styleResult.Render("  normal  ")
		}
		hardStr = styleUnsel.Render("  hard  ")
	} else {
		normStr = styleUnsel.Render("  normal  ")
		if m.focusRow == 1 {
			hardStr = styleSel.Render(" [ hard ] ")
		} else {
			hardStr = styleResult.Render("   hard   ")
		}
	}

	diffSelector := fmt.Sprintf("    mode  ·  %s %s", normStr, hardStr)

	// Pad the shorter string with spaces on the right so they center identically
	w1 := lipgloss.Width(selector)
	w2 := lipgloss.Width(diffSelector)
	if w1 > w2 {
		diffSelector += strings.Repeat(" ", w1-w2)
	} else if w2 > w1 {
		selector += strings.Repeat(" ", w2-w1)
	}

	b.WriteString(center(selector, m.width) + "\n\n") // added an extra newline for vertical spacing
	b.WriteString(center(diffSelector, m.width) + "\n\n\n")

	hint := styleDim.Render("press <enter> to start · <esc> to quit")
	b.WriteString(center(hint, m.width) + "\n")

	return b.String()
}

func (m model) renderHeader(seconds int, wpm string) string {
	margin := 6
	timerStr := styleTimer.Render(fmt.Sprintf("%ds", seconds))
	mode := "normal"
	if m.isHard {
		mode = "hard"
	}
	modeStr := styleMode.Render(mode)
	wpmStr := styleWPM.Render(wpm)
	left := timerStr + "  " + modeStr
	contentWidth := max(m.width-margin*2, 20)
	gap := max(contentWidth-lipgloss.Width(left)-lipgloss.Width(wpmStr), 0)
	pad := strings.Repeat(" ", margin)
	return "\n\n" + pad + left + strings.Repeat(" ", gap) + wpmStr + "\n\n\n"
}

func (m model) viewWaiting() string {
	var b strings.Builder
	b.WriteString(m.renderHeader(int(m.duration.Seconds()), "0 wpm  "))
	b.WriteString(m.renderWordLines())
	b.WriteString("\n\n")
	b.WriteString(center(styleDim.Render("  start typing..."), m.width) + "\n")
	return b.String()
}

func (m model) viewTyping() string {
	var b strings.Builder
	remaining := max(m.duration-m.elapsed, 0)
	b.WriteString(m.renderHeader(int(remaining.Seconds()), fmt.Sprintf("%.0f wpm  ", m.netWPM())))
	b.WriteString(m.renderWordLines())

	b.WriteString("\n\n")
	progress := min(m.elapsed.Seconds()/m.duration.Seconds(), 1)
	barWidth := max(m.width-8, 10)
	filled := int(progress * float64(barWidth))
	b.WriteString("    " + styleBar.Render(strings.Repeat("█", filled)) + styleBarBg.Render(strings.Repeat("░", barWidth-filled)) + "\n")
	return b.String()
}

func (m model) renderWordLines() string {
	var b strings.Builder

	margin := 6
	maxWidth := max(m.width-margin*2, 20)

	// first pass: compute line assignments using plain lengths only
	type lineSpan struct{ start, end int }
	var spans []lineSpan
	curLineLen := 0
	lineStart := 0

	for w, word := range m.words {
		plainLen := max(len(m.input[w]), len([]rune(word)))
		if curLineLen > 0 && curLineLen+2+plainLen > maxWidth {
			spans = append(spans, lineSpan{lineStart, w})
			lineStart = w
			curLineLen = 0
		}
		if curLineLen > 0 {
			curLineLen += 2
		}
		curLineLen += plainLen
	}
	spans = append(spans, lineSpan{lineStart, len(m.words)})

	// find which line the cursor is on
	currentLine := 0
	for i, s := range spans {
		if m.wordIdx >= s.start && m.wordIdx < s.end {
			currentLine = i
			break
		}
	}

	startLine := max(currentLine-1, 0)
	endLine := min(startLine+3, len(spans))

	// second pass: only render visible lines
	pad := strings.Repeat(" ", margin)
	for i := startLine; i < endLine; i++ {
		var line strings.Builder
		for w := spans[i].start; w < spans[i].end; w++ {
			if w > spans[i].start {
				line.WriteString("  ")
			}
			line.WriteString(m.renderWord(w))
		}
		b.WriteString(pad + line.String() + "\n\n")
	}

	return b.String()
}

func (m model) renderWord(w int) string {
	word := []rune(m.words[w])
	inp := m.input[w]
	var out strings.Builder

	for c, ch := range word {
		if w == m.wordIdx && c == len(inp) {
			out.WriteString(styleCursor.Render(string(ch)))
		} else if c < len(inp) {
			if inp[c] == ch {
				out.WriteString(styleCorrect.Render(string(ch)))
			} else {
				out.WriteString(styleWrong.Render(string(ch)))
			}
		} else {
			if w < m.wordIdx {
				out.WriteString(styleWrong.Render(string(ch)))
			} else {
				out.WriteString(styleUntyped.Render(string(ch)))
			}
		}
	}

	// extra characters beyond word length
	for c := len(word); c < len(inp); c++ {
		out.WriteString(styleExtra.Render(string(inp[c])))
	}

	// cursor at end if input matches or exceeds word length
	if w == m.wordIdx && len(inp) >= len(word) {
		out.WriteString(styleCursor.Render(" "))
	}

	return out.String()
}

func (m model) viewDone() string {
	var b strings.Builder

	net := m.netWPM()
	raw := m.grossWPM()
	acc := m.accuracy()
	leftLines := []string{
		styleTitle.Render("Overview"),
		fmt.Sprintf("Adjusted WPM: %.1f", net),
		fmt.Sprintf("Accuracy: %.1f%%", acc),
		fmt.Sprintf("Raw WPM: %.1f", raw),
		fmt.Sprintf("Correct Keypresses: %d/%d", m.correctKeypresses, m.totalKeypresses),
	}

	worst := m.worstKeys(5)
	rightLines := []string{styleTitle.Render("Worst Keys")}
	if len(worst) == 0 {
		rightLines = append(rightLines, styleDim.Render("- no key data"))
	} else {
		for _, row := range worst {
			rightLines = append(rightLines, fmt.Sprintf("- %c at %.1f%% accuracy", row.key, row.acc))
		}
	}

	panelWidth := max((m.width-6)/2, 24)
	panelHeight := max(len(leftLines), len(rightLines))
	leftPanel := stylePanel.Width(panelWidth).Height(panelHeight).Render(strings.Join(leftLines, "\n"))
	rightPanel := stylePanel.Width(panelWidth).Height(panelHeight).Render(strings.Join(rightLines, "\n"))
	b.WriteString("\n")
	b.WriteString(center(lipgloss.JoinHorizontal(lipgloss.Top, leftPanel, " ", rightPanel), m.width))
	b.WriteString("\n\n")
	b.WriteString(m.renderResultsChart(max(m.width-4, 30), max(m.height-16, 10)))
	b.WriteString("\n")
	b.WriteString(center(styleDim.Render("tab restart  |  esc quit"), m.width))
	b.WriteString("\n")
	return b.String()
}

type worstKeyRow struct {
	key rune
	acc float64
}

func (m model) worstKeys(limit int) []worstKeyRow {
	rows := make([]worstKeyRow, 0, len(m.keyStats))
	for key, stat := range m.keyStats {
		if stat.total == 0 || !unicode.IsPrint(key) {
			continue
		}
		acc := float64(stat.correct) / float64(stat.total) * 100
		rows = append(rows, worstKeyRow{key: key, acc: acc})
	}

	sort.Slice(rows, func(i, j int) bool {
		if rows[i].acc == rows[j].acc {
			return rows[i].key < rows[j].key
		}
		return rows[i].acc < rows[j].acc
	})

	if len(rows) > limit {
		rows = rows[:limit]
	}
	return rows
}

func (m model) renderResultsChart(width, rows int) string {
	var b strings.Builder
	series := m.rollingWPM
	if len(series) == 0 {
		b.WriteString(styleTitle.Render("Chart") + "\n")
		b.WriteString(styleDim.Render("No keypress data recorded."))
		return b.String()
	}

	plotWidth := max(width-8, 20)
	if len(series) > plotWidth {
		series = series[len(series)-plotWidth:]
	}
	plotWidth = len(series)

	minV, maxV := series[0], series[0]
	for _, v := range series {
		minV = min(minV, v)
		maxV = max(maxV, v)
	}
	minAxis := float64(int(minV/5) * 5)
	maxAxis := float64(int((maxV+4.999)/5) * 5)
	if maxAxis-minAxis < 20 {
		maxAxis = minAxis + 20
	}

	grid := make([][]rune, rows)
	for i := range grid {
		grid[i] = make([]rune, plotWidth)
		for j := range grid[i] {
			grid[i][j] = ' '
		}
	}
	for x, v := range series {
		pos := 0
		if maxAxis > minAxis {
			pos = int(((v - minAxis) / (maxAxis - minAxis)) * float64(rows-1))
		}
		y := rows - 1 - pos
		grid[y][x] = '.'
	}

	b.WriteString(styleTitle.Render("Chart") + "\n")
	b.WriteString(styleDim.Render(fmt.Sprintf("%.0f WPM (10-keypress rolling average)", maxAxis)) + "\n")
	for i := 0; i < rows; i++ {
		level := maxAxis - (float64(i)/float64(rows-1))*(maxAxis-minAxis)
		label := fmt.Sprintf("%3.0f", level)
		b.WriteString(styleDim.Render(label + " |"))
		for _, ch := range grid[i] {
			if ch == '.' {
				b.WriteString(styleChartPt.Render("█"))
			} else {
				b.WriteRune(' ')
			}
		}
		b.WriteString("\n")
	}
	b.WriteString(styleDim.Render("    +"+strings.Repeat("-", plotWidth)) + "\n")
	b.WriteString(styleDim.Render(fmt.Sprintf("%*s", 5+plotWidth, "Keystrokes")))
	return b.String()
}

func center(s string, width int) string {
	w := lipgloss.Width(s)
	if w >= width {
		return s
	}
	pad := (width - w) / 2
	return strings.Repeat(" ", pad) + s
}

// -- main --

func main() {
	p := tea.NewProgram(newModel(), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
