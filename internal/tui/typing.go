package tui

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
)

var typingWords = strings.Fields(`the be to of and a in that have it for not on with as you do at this but by from they we say or an will my one all would there their what so up out if about who get which go me when make can like time no just know take people into year your good some could them see other than then now look only come its over think also back after use two how our work first well way even new want because any these give day most us great point large hand early place long thing world life still number group problem fact keep light play small sound start show river write state power left right open close turn move night water house paper story`)

type typingTest struct {
	target  []rune
	typed   []rune
	start   time.Time
	end     time.Time
	errors  int
	running bool
}

func (y *typingTest) reset(n int) {
	w := make([]string, n)
	for i := range w {
		w[i] = typingWords[rand.IntN(len(typingWords))]
	}
	*y = typingTest{target: []rune(strings.Join(w, " ")), running: true}
}

func (y *typingTest) key(s, text string) {
	switch {
	case s == "backspace":
		if len(y.typed) > 0 {
			y.typed = y.typed[:len(y.typed)-1]
		}
		return
	case s == "space":
		text = " "
	case text == "":
		return
	}
	if y.start.IsZero() {
		y.start = time.Now()
	}
	for _, r := range text {
		if len(y.typed) >= len(y.target) {
			break
		}
		if r != y.target[len(y.typed)] {
			y.errors++
		}
		y.typed = append(y.typed, r)
	}
	if len(y.typed) >= len(y.target) {
		y.end, y.running = time.Now(), false
	}
}

func (y *typingTest) stats() (wpm, acc float64) {
	if y.start.IsZero() {
		return 0, 0
	}
	end := y.end
	if end.IsZero() {
		end = time.Now()
	}
	good := 0
	for i, r := range y.typed {
		if r == y.target[i] {
			good++
		}
	}
	if mins := end.Sub(y.start).Minutes(); mins > 0 {
		wpm = float64(good) / 5 / mins
	}
	if total := len(y.typed) + y.errors - y.wrongNow(); total > 0 {
		acc = 100 * float64(total-y.errors) / float64(total)
	}
	return max(wpm, 0), max(acc, 0)
}

func (y *typingTest) wrongNow() int {
	n := 0
	for i, r := range y.typed {
		if r != y.target[i] {
			n++
		}
	}
	return n
}

func (y *typingTest) view(t theme, w int) string {
	ok, bad, todo := t.text(), t.errStyle().Underline(true), t.dim()
	cur := lipgloss.NewStyle().Reverse(true)
	var b strings.Builder
	for i, r := range y.target {
		switch {
		case i < len(y.typed) && y.typed[i] == r:
			b.WriteString(ok.Render(string(r)))
		case i < len(y.typed):
			b.WriteString(bad.Render(string(r)))
		case i == len(y.typed) && y.running:
			b.WriteString(cur.Render(string(r)))
		default:
			b.WriteString(todo.Render(string(r)))
		}
	}
	wpm, acc := y.stats()
	out := []string{lipgloss.NewStyle().Width(min(w, 72)).Render(b.String()), ""}
	if !y.start.IsZero() {
		line := fmt.Sprintf("%.0f wpm   %.0f%% accuracy", wpm, acc)
		if !y.running {
			line += "   done"
		}
		out = append(out, t.bold().Render(line))
	}
	return strings.Join(out, "\n")
}
