package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/zored/d100h/proto"
	"github.com/zored/d100h/transport"
)

var dialButtonNames = [...]string{
	"верх левая", "верх средняя", "верх нижняя", "левая верхняя",
	"правая верхняя", "левая нижняя", "правая нижняя", "крутилка",
}

type tuiButton struct {
	pressed bool
	count   int
}

type dialTUI struct {
	ctx     context.Context
	session *session
	started time.Time
	lastAck time.Time
	err     error

	buttons    [8]tuiButton
	lastEvent  string
	lastTurn   time.Time
	direction  string
	steps      int
	position   int
	gain       int
	clicksPerS float64
}

type tuiReport struct {
	report transport.Report
	at     time.Time
}

type tuiHeartbeat struct {
	at  time.Time
	err error
}

func runDialTUI(ctx context.Context, s *session) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	model := &dialTUI{ctx: ctx, session: s, started: time.Now(), gain: 1, lastEvent: "—"}
	program := tea.NewProgram(model, tea.WithAltScreen(), tea.WithContext(ctx), tea.WithoutSignalHandler())
	_, err := program.Run()
	if err != nil && !errors.Is(err, tea.ErrProgramKilled) {
		return err
	}
	if err != nil && ctx.Err() == nil {
		return err
	}
	return model.err
}

func (m *dialTUI) Init() tea.Cmd {
	return tea.Batch(m.receive(), m.heartbeat(0))
}

func (m *dialTUI) receive() tea.Cmd {
	return func() tea.Msg {
		select {
		case <-m.ctx.Done():
			return nil
		case report, ok := <-m.session.Reports():
			if !ok {
				report.Err = io.EOF
			}
			return tuiReport{report: report, at: time.Now()}
		}
	}
}

func (m *dialTUI) heartbeat(delay time.Duration) tea.Cmd {
	return func() tea.Msg {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-m.ctx.Done():
			return nil
		case <-timer.C:
			if m.ctx.Err() != nil {
				return nil
			}
			err := m.session.send(proto.KeepAlive())
			return tuiHeartbeat{at: time.Now(), err: err}
		}
	}
}

func (m *dialTUI) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			return m, tea.Quit
		}
	case tuiHeartbeat:
		if msg.err != nil {
			m.err = fmt.Errorf("GATT keep-alive: %w", msg.err)
			return m, tea.Quit
		}
		ref := m.lastAck
		if ref.IsZero() {
			ref = m.started
		}
		if msg.at.Sub(ref) > 4*time.Second {
			m.err = errors.New("GATT keep-alive: no acknowledgement for 4s")
			return m, tea.Quit
		}
		return m, m.heartbeat(1020 * time.Millisecond)
	case tuiReport:
		if msg.report.Err != nil {
			m.err = fmt.Errorf("GATT input: %w", msg.report.Err)
			return m, tea.Quit
		}
		if event, ok := proto.DecodeEvent(msg.report.Data); ok {
			m.applyEvent(event, msg.at)
		} else if plain, err := proto.DecodeFrame(msg.report.Data); err == nil &&
			bytes.HasPrefix(plain, []byte{0x06, 0x01, 0x23, 0x10, 0x01}) {
			m.lastAck = msg.at
		}
		return m, m.receive()
	}
	return m, nil
}

func (m *dialTUI) applyEvent(event proto.Event, at time.Time) {
	if event.Kind == "turn" {
		step, direction := 1, "вправо"
		if event.Direction == "ccw" {
			step, direction = -1, "влево"
		}

		m.gain, m.clicksPerS = 1, 0
		if gap := at.Sub(m.lastTurn); event.Direction == m.direction && gap > 0 && !m.lastTurn.IsZero() {
			m.clicksPerS = float64(time.Second) / float64(gap)
			switch {
			case gap <= 80*time.Millisecond:
				m.gain = 4
			case gap <= 160*time.Millisecond:
				m.gain = 2
			}
		}
		m.steps += step
		m.position += step * m.gain
		m.lastTurn, m.direction = at, event.Direction
		m.lastEvent = "поворот " + direction
		return
	}

	state := "отпускание"
	if event.Kind == "press" {
		state = "нажатие"
	}
	if event.Button > 0 && int(event.Button) <= len(m.buttons) {
		button := &m.buttons[event.Button-1]
		button.pressed = event.Kind == "press"
		if button.pressed {
			button.count++
		}
		m.lastEvent = dialButtonNames[event.Button-1] + ": " + state
	} else if event.Function != nil {
		m.lastEvent = fmt.Sprintf("функция 0x%02x: %s", *event.Function, state)
	}
}

func (m *dialTUI) View() string {
	var out strings.Builder
	link := "ждём keep-alive"
	if !m.lastAck.IsZero() {
		link = "keep-alive подтверждён"
	}
	fmt.Fprintf(&out, "Ulanzi D100H · GATT\n%s\n\n", link)
	fmt.Fprintf(&out, "Шаги: %+d   Позиция с ускорением: %+d\n", m.steps, m.position)
	fmt.Fprintf(&out, "Последний темп: %.1f щелчков/с   ×%d\n\n", m.clicksPerS, m.gain)
	fmt.Fprintf(&out, "Верх     Л %s  Ц %s  Н %s\n", m.button(1), m.button(2), m.button(3))
	fmt.Fprintf(&out, "Слева    ↑ %s  ↓ %s\n", m.button(4), m.button(6))
	fmt.Fprintf(&out, "Справа   ↑ %s  ↓ %s\n", m.button(5), m.button(7))
	fmt.Fprintf(&out, "Крутилка   %s\n\n", m.button(8))
	fmt.Fprintf(&out, "Последнее событие: %s\n\n", m.lastEvent)
	out.WriteString("● нажата · число нажатий     q / Esc — выход\n")
	return out.String()
}

func (m *dialTUI) button(number int) string {
	button := m.buttons[number-1]
	marker := "○"
	if button.pressed {
		marker = "●"
	}
	return fmt.Sprintf("[%s %d]", marker, button.count)
}
