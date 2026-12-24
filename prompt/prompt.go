package prompt

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"

	"ganymede-cli/banner"
	"ganymede-cli/config"
	"ganymede-cli/console"
	"ganymede-cli/hotkey"
)

var (
	msvcrt    = syscall.NewLazyDLL("msvcrt.dll")
	getchProc = msvcrt.NewProc("_getch")
	kbhitProc = msvcrt.NewProc("_kbhit")

	// stdin is shared by all prompts: a reader per prompt would buffer, and
	// lose, the answers piped for the following ones.
	stdin = bufio.NewReader(os.Stdin)
)

// ErrCancelled is returned when the user leaves a prompt with Esc.
var ErrCancelled = errors.New("cancelled")

// Prompt palette
var (
	cyan  = banner.Color{R: 56, G: 189, B: 248}
	gray  = banner.Color{R: 156, G: 163, B: 175}
	neon  = banner.Color{R: 57, G: 255, B: 20}
	red   = banner.Color{R: 239, G: 68, B: 68}
	gold  = banner.Color{R: 251, G: 191, B: 36}
	green = banner.Color{R: 52, G: 199, B: 89}
)

// Option represents a selectable item in Next.js style prompts
type Option struct {
	ID          string
	Label       string
	Badge       string
	Description string

	// Options with ShowAvailability set can only be confirmed when Available.
	ShowAvailability bool
	Available        bool
	Warning          string
}

func (o Option) selectable() bool { return !o.ShowAvailability || o.Available }

func drainKeyboardBuffer() {
	time.Sleep(20 * time.Millisecond)
	for {
		if r, _, _ := kbhitProc.Call(); r == 0 {
			return
		}
		getchProc.Call()
	}
}

// readKey reads a single keypress without waiting for enter
func readKey() (int, int) {
	r, _, _ := getchProc.Call()
	code := int(int32(r))
	if code == 0 || code == 224 {
		r2, _, _ := getchProc.Call()
		return 0, int(int32(r2)) // Extended key: 72=Up, 80=Down
	}
	return code, 0
}

// Select displays an interactive Next.js style radio selection prompt. It
// returns ErrCancelled when the user presses Esc.
func Select(question string, options []Option, defaultIdx int) (int, error) {
	if defaultIdx < 0 || defaultIdx >= len(options) {
		defaultIdx = 0
	}
	if !console.Interactive {
		return fallbackSelect(stdin, question, options, defaultIdx)
	}

	drainKeyboardBuffer()
	selected := defaultIdx
	lines := len(options) + 2

	// Hide the cursor, and clip long lines instead of wrapping them: the menu
	// is redrawn by moving up a fixed number of lines.
	fmt.Print("\x1b[?25l\x1b[?7l")
	restore := func() { fmt.Print("\x1b[?7h\x1b[?25h") }
	defer restore()

	fmt.Print(renderMenu(question, options, selected))
	for {
		primary, ext := readKey()
		previous := selected

		switch {
		case primary == 3: // Ctrl+C
			restore()
			fmt.Println()
			os.Exit(130)

		case primary == 27: // Esc
			clearMenu(lines)
			fmt.Printf("%s✖ %s%s\n", gray.RGB(), question, banner.Reset())
			return 0, ErrCancelled

		case primary == 13 || primary == 10:
			if !options[selected].selectable() {
				continue
			}
			drainKeyboardBuffer()
			clearMenu(lines)
			fmt.Printf("%s%s✔%s %s%s%s %s›%s %s%s%s\n",
				banner.Bold(), green.RGB(), banner.Reset(),
				banner.Bold(), question, banner.Reset(),
				gray.RGB(), banner.Reset(),
				banner.Bold(), options[selected].Label, banner.Reset(),
			)
			return selected, nil

		case ext == 72 || primary == 'k' || primary == 'K':
			selected = (selected + len(options) - 1) % len(options)

		case ext == 80 || primary == 'j' || primary == 'J':
			selected = (selected + 1) % len(options)

		case primary >= '1' && primary <= '9' && primary-'1' < len(options):
			selected = primary - '1'
		}

		if selected != previous {
			fmt.Printf("\r\x1b[%dA%s", lines, renderMenu(question, options, selected))
		}
	}
}

func clearMenu(lines int) {
	fmt.Printf("\r\x1b[%dA\x1b[J", lines)
}

// renderMenu draws the question, one line per option and a hint line.
func renderMenu(question string, options []Option, selected int) string {
	var out strings.Builder
	fmt.Fprintf(&out, "\x1b[2K%s%s?%s %s%s%s\n",
		banner.Bold(), cyan.RGB(), banner.Reset(),
		banner.Bold(), question, banner.Reset())

	for i, opt := range options {
		out.WriteString("\x1b[2K")
		if i == selected {
			fmt.Fprintf(&out, "  %s%s❯ ● %s%s", banner.Bold(), neon.RGB(), opt.Label, banner.Reset())
		} else {
			fmt.Fprintf(&out, "    %s○ %s%s", gray.RGB(), opt.Label, banner.Reset())
		}
		if opt.Badge != "" {
			fmt.Fprintf(&out, "  %s%s%s", gold.RGB(), opt.Badge, banner.Reset())
		}
		if opt.ShowAvailability {
			if opt.Available {
				fmt.Fprintf(&out, "  %s[✓ Available]%s", cyan.RGB(), banner.Reset())
			} else {
				fmt.Fprintf(&out, "  %s[✗ In use]%s", red.RGB(), banner.Reset())
			}
		}
		if opt.Description != "" {
			fmt.Fprintf(&out, " %s- %s%s", gray.RGB(), opt.Description, banner.Reset())
		}
		out.WriteString("\n")
	}

	out.WriteString("\x1b[2K")
	if opt := options[selected]; opt.Warning != "" {
		fmt.Fprintf(&out, "    %s⚠ %s%s\n", gold.RGB(), opt.Warning, banner.Reset())
	} else {
		fmt.Fprintf(&out, "    %s(↑/↓ to move, Enter to confirm, Esc to cancel)%s\n", gray.RGB(), banner.Reset())
	}
	return out.String()
}

// fallbackSelect reads a numbered answer when there is no interactive console.
func fallbackSelect(in *bufio.Reader, question string, options []Option, defaultIdx int) (int, error) {
	fmt.Printf("\n? %s\n", question)
	for i, opt := range options {
		line := fmt.Sprintf("  [%d] %s", i+1, opt.Label)
		if !opt.selectable() {
			line += " (in use)"
		}
		if opt.Description != "" {
			line += " - " + opt.Description
		}
		fmt.Println(line)
	}
	fmt.Printf("Select [1-%d] (default %d): ", len(options), defaultIdx+1)

	text, err := in.ReadString('\n')
	if err != nil && err != io.EOF {
		return 0, err
	}
	fmt.Println()

	idx := defaultIdx
	if text = strings.TrimSpace(text); text != "" {
		n, err := strconv.Atoi(text)
		if err != nil || n < 1 || n > len(options) {
			return 0, fmt.Errorf("invalid choice '%s': expected a number from 1 to %d", text, len(options))
		}
		idx = n - 1
	}
	if !options[idx].selectable() {
		return 0, fmt.Errorf("'%s' is in use by another application", options[idx].Label)
	}
	return idx, nil
}

// selectID runs Select with the option identified by current preselected and
// returns the chosen ID.
func selectID(question string, options []Option, current string) (string, error) {
	defaultIdx := 0
	for i, opt := range options {
		if opt.ID == current {
			defaultIdx = i
		}
	}
	idx, err := Select(question, options, defaultIdx)
	if err != nil {
		return "", err
	}
	return options[idx].ID, nil
}

// RunSetupWizard asks the 3 setup questions and returns the updated settings.
// Nothing is saved or applied. activeHotkey is described at PromptHotkey.
func RunSetupWizard(current config.Config, activeHotkey string) (*config.Config, error) {
	cfg := current

	fmt.Println()
	fmt.Printf("  %s%sWelcome to Ganymede! Choose 3 quick preferences to get started:%s\n\n",
		banner.Bold(), gold.RGB(), banner.Reset())

	var err error
	if cfg.ColorMode, err = PromptColorMode(cfg.ColorMode); err != nil {
		return nil, err
	}
	if cfg.Hotkey, err = PromptHotkey(cfg.Hotkey, activeHotkey); err != nil {
		return nil, err
	}
	if cfg.Startup, err = PromptStartup(cfg.Startup); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// PromptColorMode prompts for color mode selection
func PromptColorMode(currentMode string) (string, error) {
	return selectID("In which color mode do you want to copy the code to?", []Option{
		{ID: "hex", Label: "HEX", Description: "#6366F1"},
		{ID: "rgb", Label: "RGB", Description: "rgb(99, 102, 241)"},
		{ID: "cmyk", Label: "CMYK", Description: "cmyk(59%, 58%, 0%, 5%)"},
	}, currentMode)
}

// PromptHotkey scans and prompts for hotkey selection. activeHotkey is the
// hotkey held by our own running listener, or empty: it is ours to choose,
// although Windows reports it as taken.
func PromptHotkey(currentHotkey, activeHotkey string) (string, error) {
	presets := hotkey.ScanPresetOptions()
	known := false
	for _, p := range presets {
		known = known || p.Key == currentHotkey
	}
	if mods, vk, label, err := hotkey.ParseHotkey(currentHotkey); !known && err == nil {
		presets = append(presets, hotkey.HotkeyOption{
			Key: currentHotkey, Label: label, Description: "Your current custom hotkey",
			Available: hotkey.CheckAvailability(mods, vk),
		})
	}

	var options []Option
	current := ""
	for _, p := range presets {
		opt := Option{
			ID:               p.Key,
			Label:            p.Label,
			Description:      p.Description,
			Available:        p.Available || p.Key == activeHotkey,
			ShowAvailability: true,
		}
		if p.Key == "win+alt+p" {
			opt.Badge = "(Recommended)"
		}
		if !opt.Available {
			opt.Warning = "Used by another application or Windows. Please choose a different one."
		} else if current == "" || p.Key == currentHotkey {
			current = p.Key
		}
		options = append(options, opt)
	}
	return selectID("Choose your global hotkey to activate Ganymede:", options, current)
}

// PromptStartup prompts for startup setting
func PromptStartup(currentStartup bool) (bool, error) {
	current := "no"
	if currentStartup {
		current = "yes"
	}
	id, err := selectID("Start Ganymede automatically when you log in to Windows?", []Option{
		{ID: "yes", Label: "Yes", Badge: "(Recommended)", Description: "Your hotkey is always ready"},
		{ID: "no", Label: "No", Description: "Run 'ganymede start' yourself each session"},
	}, current)
	return id == "yes", err
}

// PromptTheme prompts for banner color theme
func PromptTheme(currentTheme string) (string, error) {
	return selectID("Choose your terminal aesthetic & banner theme:", []Option{
		{ID: "ganymede", Label: "Ganymede", Description: "Indigo -> Violet -> Hot Pink -> Amber Gold"},
		{ID: "cyberpunk", Label: "Cyberpunk", Description: "Neon Pink -> Royal Purple -> Electric Cyan"},
		{ID: "rainbow", Label: "Rainbow", Description: "Continuous spectrum from vivid Red to Deep Violet"},
		{ID: "sunset", Label: "Sunset", Description: "Deep Crimson -> Warm Gold"},
		{ID: "aurora", Label: "Aurora", Description: "Emerald Green -> Cyan -> Deep Violet"},
	}, currentTheme)
}

// RunConfigMenu asks which setting to change and returns the name of the
// matching 'ganymede config' subcommand, or "wizard".
func RunConfigMenu(cfg *config.Config, startupEnabled bool) (string, error) {
	onOff := map[bool]string{true: "Enabled", false: "Disabled"}
	return selectID("What would you like to configure?", []Option{
		{ID: "mode", Label: "Color Mode", Badge: strings.ToUpper(cfg.ColorMode), Description: "Clipboard copy format"},
		{ID: "hotkey", Label: "Eyedropper Hotkey", Badge: hotkey.Label(cfg.Hotkey), Description: "Choose a free shortcut"},
		{ID: "startup", Label: "Windows Startup", Badge: onOff[startupEnabled], Description: "Start the listener on login"},
		{ID: "theme", Label: "Color Theme", Badge: cfg.Theme, Description: "CLI palette & banner"},
		{ID: "sound", Label: "Sound Chime", Badge: onOff[cfg.Sound], Description: "Toggle the sound on pick"},
		{ID: "wizard", Label: "Run Complete Setup Wizard", Description: "Answer all setup questions again"},
	}, "mode")
}
