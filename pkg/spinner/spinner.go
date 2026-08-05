package spinner

import (
	"fmt"
	"os"
	"sync"
	"time"

	"golang.org/x/term"
)

type Spinner struct {
	message string
	stopCh  chan struct{}
	wg      sync.WaitGroup
	mu      sync.Mutex
	active  bool
}

func New(message string) *Spinner {
	return &Spinner{
		message: message,
		stopCh:  make(chan struct{}),
	}
}

func (s *Spinner) Start() {
	s.mu.Lock()
	s.active = true
	s.mu.Unlock()

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
		i := 0
		ticker := time.NewTicker(80 * time.Millisecond)
		defer ticker.Stop()

		isTTY := term.IsTerminal(int(os.Stdout.Fd()))

		for {
			select {
			case <-s.stopCh:
				if isTTY {
					fmt.Print("\r\033[K")
				}
				return
			case <-ticker.C:
				s.mu.Lock()
				msg := s.message
				s.mu.Unlock()

				if isTTY {
					frame := frames[i%len(frames)]
					fmt.Printf("\r\033[36m%s\033[0m %s", frame, msg)
				}
				i++
			}
		}
	}()
}

func (s *Spinner) UpdateMessage(msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.message = msg
}

func (s *Spinner) Stop(successMessage string) {
	s.mu.Lock()
	if !s.active {
		s.mu.Unlock()
		return
	}
	s.active = false
	s.mu.Unlock()

	close(s.stopCh)
	s.wg.Wait()

	if successMessage != "" {
		if term.IsTerminal(int(os.Stdout.Fd())) {
			fmt.Printf("\r\033[32m✔\033[0m %s\n", successMessage)
		} else {
			fmt.Printf("✔ %s\n", successMessage)
		}
	}
}

func (s *Spinner) StopFail(failMessage string) {
	s.mu.Lock()
	if !s.active {
		s.mu.Unlock()
		return
	}
	s.active = false
	s.mu.Unlock()

	close(s.stopCh)
	s.wg.Wait()

	if failMessage != "" {
		if term.IsTerminal(int(os.Stdout.Fd())) {
			fmt.Printf("\r\033[31m✖\033[0m %s\n", failMessage)
		} else {
			fmt.Printf("✖ %s\n", failMessage)
		}
	}
}
