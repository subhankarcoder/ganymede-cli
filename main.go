package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"ganymede-cli/banner"
	"ganymede-cli/clihelp"
	"ganymede-cli/colorutil"
	"ganymede-cli/config"
	"ganymede-cli/console"
	"ganymede-cli/daemon"
	"ganymede-cli/hotkey"
	"ganymede-cli/picker"
	"ganymede-cli/prompt"
	"ganymede-cli/startup"
)

// CLI palette
var (
	cyan  = banner.Color{R: 56, G: 189, B: 248}
	gold  = banner.Color{R: 251, G: 191, B: 36}
	green = banner.Color{R: 52, G: 199, B: 89}
	red   = banner.Color{R: 239, G: 68, B: 68}
	dim   = banner.Color{R: 156, G: 163, B: 175}
)

func main() {
	themeFlag := flag.String("theme", "", "Color theme (ganymede, rainbow, cyberpunk, sunset, aurora)")
	animateFlag := flag.Bool("animate", true, "Animate the banner reveal")
	prismFlag := flag.Bool("prism", false, "Show the prism character illustration")
	helpFlag := flag.Bool("help", false, "Display help instructions")
	versionFlag := flag.Bool("version", false, "Display version information")
	flag.BoolVar(versionFlag, "v", false, "Display version information (shorthand)")
	silentFlag := flag.Bool("silent", false, "Silent execution mode for background startup")
	flag.Usage = func() { fmt.Fprintln(os.Stderr, "Run 'ganymede help' for available commands and options.") }

	flag.Parse()
	args := flag.Args()

	if *versionFlag {
		printVersion()
		return
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: %v. Using default settings.\n", err)
	}

	activeTheme := cfg.Theme
	if *themeFlag != "" {
		activeTheme = *themeFlag
	}

	if *helpFlag {
		clihelp.PrintFullHelp(activeTheme)
		return
	}

	// If no arguments provided
	if len(args) == 0 {
		if *prismFlag {
			banner.PrintIllustration(activeTheme, *animateFlag)
		}
		banner.PrintBanner(activeTheme, *animateFlag)
		printInteractiveWelcome(cfg)
		return
	}

	cmd := strings.ToLower(args[0])
	subArgs := args[1:]

	switch cmd {
	case "version":
		printVersion()

	case "init", "install", "setup":
		handleInit(cfg)

	case "pick", "capture", "eyedropper":
		handlePick(cfg.ColorMode, cfg.Sound)

	case "hex", "rgb", "cmyk":
		handlePick(cmd, cfg.Sound)

	case "start", "listen", "daemon":
		silent, background := *silentFlag, false
		for _, a := range subArgs {
			switch strings.ToLower(a) {
			case "--silent", "-silent", "/silent":
				silent = true
			case "--background", "-b":
				background = true
			default:
				fail("Unknown option '%s'. Usage: ganymede start [--background]", a)
			}
		}
		switch {
		case silent:
			handleSilentStart(cfg)
		case background:
			handleBackgroundStart(cfg)
		default:
			runListener(cfg, false)
		}

	case "stop":
		handleStop()

	case "config":
		handleConfig(subArgs, cfg)

	case "status":
		clihelp.PrintStatus(cfg)

	case "help":
		clihelp.PrintFullHelp(activeTheme)

	case "welcome":
		banner.PrintBanner(activeTheme, true)
		printInteractiveWelcome(cfg)

	case "prism":
		banner.PrintIllustration(activeTheme, true)
		banner.PrintBanner(activeTheme, false)

	case "demo":
		for _, th := range banner.ThemeNames {
			fmt.Printf("\n--- Theme: %s ---\n", strings.ToUpper(th))
			banner.PrintBanner(th, false)
		}

	default:
		fail("Unknown command '%s'. Run 'ganymede help' for available commands.", cmd)
	}
}

func printVersion() {
	fmt.Printf("Ganymede CLI v%s\n", strings.TrimPrefix(banner.Version, "v"))
}

// fail prints an error and exits with status 1.
func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "Error: "+format+"\n", args...)
	os.Exit(1)
}

// exitOnPromptError ends the command when a prompt gave no answer.
func exitOnPromptError(err error) {
	if errors.Is(err, prompt.ErrCancelled) {
		fmt.Println("No changes made.")
		os.Exit(0)
	}
	if err != nil {
		fail("%v", err)
	}
}

func success(format string, args ...any) {
	fmt.Printf("%s%s✔%s %s\n", banner.Bold(), green.RGB(), banner.Reset(), fmt.Sprintf(format, args...))
}

func warn(format string, args ...any) {
	fmt.Printf("%s⚠ %s%s\n", gold.RGB(), fmt.Sprintf(format, args...), banner.Reset())
}

func rule(width int) {
	fmt.Println("  " + dim.RGB() + strings.Repeat("─", width) + banner.Reset())
}

func save(cfg *config.Config) {
	if err := config.Save(cfg); err != nil {
		fail("%v", err)
	}
}

// activeHotkey returns the hotkey held by our own listener, if one is running.
func activeHotkey(cfg *config.Config) string {
	if daemon.IsRunning() {
		return cfg.Hotkey
	}
	return ""
}

func handleInit(cfg *config.Config) {
	next, err := prompt.RunSetupWizard(*cfg, activeHotkey(cfg))
	exitOnPromptError(err)
	save(next)

	startupErr := setStartup(next.Startup)

	// Start listening now rather than at the next login.
	var listenErr error
	if daemon.IsRunning() {
		daemon.NotifyReload()
	} else if next.Startup {
		listenErr = daemon.StartBackground()
	}

	banner.PrintWelcomeBanner(next.Theme)
	printSetupSummary(next)
	if startupErr != nil {
		warn("Could not update Windows startup: %v", startupErr)
	}
	if listenErr != nil {
		warn("%v", listenErr)
	}
}

func setStartup(enable bool) error {
	if enable {
		return startup.Enable()
	}
	return startup.Disable()
}

func printSetupSummary(cfg *config.Config) {
	cfgPath, _ := config.GetConfigPath()
	bold, reset := banner.Bold(), banner.Reset()

	rule(68)
	fmt.Printf("  %s%s✨ Ganymede Setup Complete!%s\n", bold, green.RGB(), reset)
	rule(68)
	fmt.Printf("  • %sColor Mode:%s        %s%s%s\n", bold, reset, cyan.RGB(), strings.ToUpper(cfg.ColorMode), reset)
	fmt.Printf("  • %sEyedropper Hotkey:%s %s%s%s\n", bold, reset, gold.RGB(), hotkey.Label(cfg.Hotkey), reset)
	if cfg.Startup {
		fmt.Printf("  • %sWindows Startup:%s   %sEnabled%s\n", bold, reset, green.RGB(), reset)
	} else {
		fmt.Printf("  • %sWindows Startup:%s   %sDisabled%s\n", bold, reset, dim.RGB(), reset)
	}
	fmt.Printf("  • %sConfig File:%s       %s%s%s\n", bold, reset, dim.RGB(), cfgPath, reset)
	rule(68)

	fmt.Println()
	if daemon.IsRunning() {
		fmt.Printf("  %sReady! Press %s anywhere to pick a color.%s\n\n", bold, hotkey.Label(cfg.Hotkey), reset)
	} else {
		fmt.Printf("  Run %sganymede start --background%s to activate your hotkey.\n\n", bold, reset)
	}
	fmt.Printf("  • %sganymede pick%s     - Pick a color right now\n", bold, reset)
	fmt.Printf("  • %sganymede config%s   - Change your preferences anytime\n", bold, reset)
	fmt.Printf("  • %sganymede stop%s     - Stop the background listener\n", bold, reset)
	fmt.Printf("  • %sganymede help%s     - All commands & options\n\n", bold, reset)
}

func handlePick(mode string, sound bool) {
	banner.PrintCompact()
	fmt.Printf("%sScreen eyedropper activated!%s %sClick anywhere to pick color (Esc to cancel)...%s\n",
		banner.Bold(), banner.Reset(), dim.RGB(), banner.Reset())

	// End the session cleanly on Ctrl+C or when the terminal is closed, or the
	// eyedropper would stay behind as the system cursor.
	interrupted := make(chan os.Signal, 1)
	signal.Notify(interrupted, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-interrupted
		picker.CancelAndWait(2 * time.Second)
	}()

	picked, formatted, err := picker.Pick(mode, sound)
	if errors.Is(err, picker.ErrCancelled) {
		fmt.Printf("  %sEyedropper cancelled. No color copied.%s\n", dim.RGB(), banner.Reset())
		return
	}
	if picked == nil {
		fail("could not pick a color: %v", err)
	}

	bold, reset := banner.Bold(), banner.Reset()
	fmt.Println()
	if err != nil {
		fmt.Printf("  %s%s✖ Picked %s, but it was not copied: %v%s\n", bold, red.RGB(), formatted, err, reset)
	} else {
		fmt.Printf("  %s%s✔ Copied %s to clipboard!%s\n", bold, green.RGB(), formatted, reset)
	}
	rule(50)
	if console.Color {
		fmt.Printf("  • Swatch:    %s\n", picked.ANSIColorBlock())
	}
	fmt.Printf("  • HEX:       %s%s%s\n", bold, picked.Hex(), reset)
	fmt.Printf("  • RGB:       %s\n", picked.RGBString())
	fmt.Printf("  • CMYK:      %s\n", picked.CMYKString())
	rule(50)
	fmt.Println()
	if err != nil {
		os.Exit(1)
	}
}

// handleSilentStart runs the listener for Windows startup.
func handleSilentStart(cfg *config.Config) {
	// Startup entries written by v0.1.0 launch the console program. Hand over
	// to the windowless one and update the entry.
	if exe, windowless := startup.WindowlessSibling(); windowless {
		if enabled, _, _ := startup.IsEnabled(); enabled {
			_ = startup.Enable()
		}
		if err := daemon.StartBackground(); err != nil {
			fail("could not start %s: %v", exe, err)
		}
		return
	}
	runListener(cfg, true)
}

func handleBackgroundStart(cfg *config.Config) {
	if daemon.IsRunning() {
		fmt.Printf("Ganymede is already running. Press %s to pick a color.\n", hotkey.Label(cfg.Hotkey))
		return
	}
	if err := daemon.StartBackground(); err != nil {
		fail("%v", err)
	}
	success("Ganymede is running in the background. Press %s to pick a color.", hotkey.Label(cfg.Hotkey))
}

func handleStop() {
	wasRunning, err := daemon.StopRunning()
	if err != nil {
		fail("%v", err)
	}
	if !wasRunning {
		fmt.Println("Ganymede is not running in the background.")
		return
	}
	success("Ganymede stopped.")
}

// runListener listens for the hotkey until it is told to stop.
func runListener(cfg *config.Config, silent bool) {
	ctl, err := daemon.Acquire()
	if errors.Is(err, daemon.ErrRunning) {
		if !silent {
			fmt.Printf("Ganymede is already running. Press %s to pick a color, or run 'ganymede stop' first.\n", hotkey.Label(cfg.Hotkey))
		}
		return
	}
	if err != nil {
		fail("%v", err)
	}
	defer ctl.Close()

	// A listener that was killed during a pick leaves its cursor behind.
	picker.RestoreCursors()

	interrupted := make(chan os.Signal, 1)
	signal.Notify(interrupted, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-interrupted
		ctl.RequestStop()
	}()

	commands := make(chan daemon.Command)
	go func() {
		for {
			c := ctl.Wait()
			commands <- c
			if c == daemon.Stop {
				return
			}
		}
	}()

	key, fallback := cfg.Hotkey, ""
	for {
		quit := make(chan struct{})
		ended := make(chan error, 1)
		go func(key string) {
			ended <- hotkey.Listen(key, func() {
				if !silent {
					printListening(key)
				}
			}, func() { onHotkey(silent) }, quit)
		}(key)

		select {
		case err := <-ended:
			// A hotkey set while running may be taken: keep the previous one.
			if fallback != "" && fallback != key {
				if !silent {
					warn("%v", err)
				}
				key, fallback = fallback, ""
				continue
			}
			fail("%v", err)

		case c := <-commands:
			close(quit)
			<-ended
			if c == daemon.Stop {
				picker.CancelAndWait(2 * time.Second)
				if !silent {
					fmt.Println("Ganymede listener stopped.")
				}
				return
			}
			if next, err := config.Load(); err == nil {
				key, fallback = next.Hotkey, key
			}
		}
	}
}

// onHotkey picks a color. Settings are read on every press, so changes made
// with 'ganymede config' apply to a listener that is already running.
func onHotkey(silent bool) {
	cfg, _ := config.Load()
	picked, formatted, err := picker.Pick(cfg.ColorMode, cfg.Sound)
	if silent || errors.Is(err, picker.ErrCancelled) || errors.Is(err, picker.ErrBusy) {
		return
	}
	if err != nil {
		warn("Could not copy a color: %v", err)
		return
	}
	fmt.Printf("  [%s%s%s] %s%s✔ Copied %s to clipboard%s %s (%s)\n",
		dim.RGB(), time.Now().Format("15:04:05"), banner.Reset(),
		banner.Bold(), green.RGB(), formatted, banner.Reset(),
		picked.ANSIColorBlock(), otherFormats(*picked, cfg.ColorMode))
}

// otherFormats returns the color in the two formats that were not copied.
func otherFormats(c colorutil.RGB, copied string) string {
	var out []string
	for _, mode := range []string{"hex", "rgb", "cmyk"} {
		if mode != copied {
			out = append(out, c.Format(mode))
		}
	}
	return strings.Join(out, " | ")
}

func printListening(key string) {
	bold, reset := banner.Bold(), banner.Reset()
	fmt.Println()
	rule(64)
	fmt.Printf("  %s%s✦ Ganymede is listening%s\n", bold, green.RGB(), reset)
	rule(64)
	fmt.Printf("  • %sPick a color:%s  Press %s%s%s anywhere on screen\n", bold, reset, gold.RGB(), hotkey.Label(key), reset)
	fmt.Printf("  • %sExit:%s          Press Ctrl + C or close this window\n", bold, reset)
	fmt.Printf("  • %sTip:%s           'ganymede start --background' frees this terminal\n", bold, reset)
	rule(64)
	fmt.Println()
}

func handleConfig(args []string, cfg *config.Config) {
	if len(args) == 0 {
		startupEnabled, _, _ := startup.IsEnabled()
		choice, err := prompt.RunConfigMenu(cfg, startupEnabled)
		exitOnPromptError(err)
		if choice == "wizard" {
			handleInit(cfg)
			return
		}
		args = []string{choice}
	}

	sub := strings.ToLower(args[0])
	value := ""
	if len(args) > 1 {
		// Joined, so that an unquoted "win + alt + p" works too.
		value = strings.ToLower(strings.Join(args[1:], ""))
	}

	switch sub {
	case "mode", "format":
		if value == "" {
			mode, err := prompt.PromptColorMode(cfg.ColorMode)
			exitOnPromptError(err)
			value = mode
		}
		if value != "hex" && value != "rgb" && value != "cmyk" {
			fail("Invalid mode '%s'. Supported modes: hex, rgb, cmyk", value)
		}
		cfg.ColorMode = value
		save(cfg)
		success("Color copy mode set to %s", strings.ToUpper(value))

	case "hotkey", "shortcut", "key":
		active := activeHotkey(cfg)
		if value == "" {
			key, err := prompt.PromptHotkey(cfg.Hotkey, active)
			exitOnPromptError(err)
			value = key
		}
		mods, vk, label, err := hotkey.ParseHotkey(value)
		if err != nil {
			fail("Invalid hotkey '%s': %v", value, err)
		}
		if value != active && !hotkey.CheckAvailability(mods, vk) {
			fail("%s is already in use by another program or Windows", label)
		}
		cfg.Hotkey = value
		save(cfg)
		daemon.NotifyReload()
		success("Global hotkey set to %s", label)

	case "startup", "autostart":
		var enable bool
		if value == "" {
			var err error
			current, _, _ := startup.IsEnabled()
			enable, err = prompt.PromptStartup(current)
			exitOnPromptError(err)
		} else {
			enable = parseSwitch(value, "startup <enable|disable>")
		}
		if err := setStartup(enable); err != nil {
			fail("could not update Windows startup: %v", err)
		}
		cfg.Startup = enable
		save(cfg)
		if !enable {
			success("Windows startup disabled.")
			if daemon.IsRunning() {
				fmt.Println("  The listener keeps running for now. Run 'ganymede stop' to stop it.")
			}
			return
		}
		success("Windows startup enabled. Ganymede will run in the background on login.")
		if err := daemon.StartBackground(); err != nil {
			warn("%v", err)
		}

	case "theme":
		if value == "" {
			theme, err := prompt.PromptTheme(cfg.Theme)
			exitOnPromptError(err)
			value = theme
		}
		if !banner.IsTheme(value) {
			fail("Unknown theme '%s'. Supported themes: %s", value, strings.Join(banner.ThemeNames, ", "))
		}
		cfg.Theme = value
		save(cfg)
		banner.PrintBanner(value, false)
		success("Theme set to '%s'", value)

	case "sound":
		if value == "" {
			cfg.Sound = !cfg.Sound
		} else {
			cfg.Sound = parseSwitch(value, "sound <on|off>")
		}
		save(cfg)
		success("Sound %s", map[bool]string{true: "enabled", false: "disabled"}[cfg.Sound])

	case "show", "list":
		clihelp.PrintStatus(cfg)

	default:
		fail("Unknown config option '%s'. Supported: mode, hotkey, startup, theme, sound, show", sub)
	}
}

func parseSwitch(value, usage string) bool {
	switch value {
	case "enable", "on", "true", "yes":
		return true
	case "disable", "off", "false", "no":
		return false
	}
	fail("Invalid value '%s'. Usage: ganymede config %s", value, usage)
	return false
}

func printInteractiveWelcome(cfg *config.Config) {
	bold, reset := banner.Bold(), banner.Reset()

	if !config.Exists() {
		fmt.Printf("   %s%sFirst time here?%s Run %sganymede init%s to set up your hotkey in under a minute.\n\n",
			bold, gold.RGB(), reset, bold, reset)
	}

	listener := dim.RGB() + "Stopped" + reset
	if daemon.IsRunning() {
		listener = green.RGB() + "Running" + reset
	}
	fmt.Printf("   %sCurrent Configuration:%s\n", bold, reset)
	fmt.Printf("   • Format: %s%s%s  • Hotkey: %s%s%s  • Listener: %s\n\n",
		cyan.RGB(), strings.ToUpper(cfg.ColorMode), reset,
		gold.RGB(), hotkey.Label(cfg.Hotkey), reset,
		listener,
	)

	fmt.Printf("   %sHandy Commands:%s\n", bold, reset)
	for _, c := range [][2]string{
		{"init", "Run the interactive 3-step setup wizard"},
		{"pick", "Pick a color anywhere on screen right now"},
		{"start", "Listen for the hotkey (--background to free the terminal)"},
		{"stop", "Stop the background listener"},
		{"config", "Change your preferences"},
		{"status", "Inspect active settings and hotkey health"},
		{"help", "Complete documentation of all commands"},
	} {
		fmt.Printf("   • %sganymede %-8s%s - %s\n", bold, c[0], reset, c[1])
	}
	fmt.Println()
}
