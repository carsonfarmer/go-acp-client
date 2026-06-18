package main

import (
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/codewandler/markdown/terminal"
)

var spinnerChars = []rune{'⠋', '⠙', '⠹', '⠸', '⠼', '⠴', '⠦', '⠧', '⠇', '⠏'}

// MarkdownRenderer streams markdown to stdout with a spinner pinned
// at the end of the latest output.
type MarkdownRenderer struct {
	mu     sync.Mutex
	sr     *terminal.StreamRenderer
	status string
	active bool
	stop   chan struct{}
}

func NewMarkdownRenderer() *MarkdownRenderer {
	r := &MarkdownRenderer{
		sr:   terminal.NewStreamRenderer(os.Stdout, terminal.WithAnsi(terminal.AnsiOn)),
		stop: make(chan struct{}),
	}
	go r.spin()
	return r
}

// Write clears the previous spinner, writes the markdown chunk, and redraws.
func (r *MarkdownRenderer) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	fmt.Print("\r\033[K")
	n, err := r.sr.Write(p)
	if r.active {
		fmt.Print("\r\033[K")
		fmt.Print(r.status)
	}
	return n, err
}

// Show starts the spinner.
func (r *MarkdownRenderer) Show() {
	r.mu.Lock()
	r.active = true
	r.status = "\033[94m" + string(spinnerChars[0]) + "\033[0m\033[90m Working...\033[0m"
	fmt.Print("\r\033[K")
	fmt.Print(r.status)
	os.Stdout.Sync()
	r.mu.Unlock()
}

// Hide stops the spinner and clears the status line.
func (r *MarkdownRenderer) Hide() {
	r.mu.Lock()
	r.active = false
	fmt.Print("\r\033[K")
	r.mu.Unlock()
}

// Finish stops the spinner and flushes remaining markdown output.
func (r *MarkdownRenderer) Finish() {
	r.mu.Lock()
	r.stop <- struct{}{}
	r.mu.Unlock()
	fmt.Print("\r\033[K")
	r.sr.Flush()
	fmt.Println()
}

func (r *MarkdownRenderer) spin() {
	tick := time.NewTicker(160 * time.Millisecond)
	defer tick.Stop()
	for i := 1; ; i++ {
		select {
		case <-r.stop:
			return
		case <-tick.C:
			r.mu.Lock()
			if r.active {
				r.status = "\033[94m" + string(spinnerChars[i%len(spinnerChars)]) + "\033[0m\033[90m Working...\033[0m"
				fmt.Print("\r\033[K")
				fmt.Print(r.status)
			}
			r.mu.Unlock()
		}
	}
}
