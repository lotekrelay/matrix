package matrix_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	m "github.com/nickheyer/matrix"
	"github.com/nickheyer/matrix/matrixtest"
)

func setupFilePickerDir(t *testing.T) string {
	t.Helper()
	root := t.TempDir()

	// Subdirectories (unsorted creation order to verify alphabetical dirs-first sorting).
	for _, d := range []string{"zeta", "alpha", ".hidden_dir"} {
		if err := os.Mkdir(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "alpha", "inside.go"), []byte("package alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "alpha", "notes.txt"), []byte("notes"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Root files with varied sizes and extensions.
	if err := os.WriteFile(filepath.Join(root, "README.md"), bytes.Repeat([]byte("a"), 2048), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("plain"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".secret"), []byte("shh"), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestFilePickerNavigationHiddenAndSelection(t *testing.T) {
	root := setupFilePickerDir(t)
	var selected, highlighted string

	h := matrixtest.Render(t, m.FilePicker(m.FilePickerProps{
		Dir:             root,
		ShowSize:        true,
		ShowPermissions: true,
		Height:          12,
		AutoFocus:       true,
		OnSelect:        func(p string) { selected = p },
		OnHighlight:     func(p string) { highlighted = p },
	}), matrixtest.WithSize(72, 16))

	// Directories sorted before files, hidden files excluded initially.
	screen := h.PlainText()
	h.ExpectText("..")
	h.ExpectText("alpha/")
	h.ExpectText("zeta/")
	h.ExpectText("main.go")
	h.ExpectText("README.md")
	h.ExpectText("2.0 KB")
	h.ExpectText("drwxr")
	h.ExpectText("-rw-")
	if h.Contains(".secret") || h.Contains(".hidden_dir") {
		t.Fatalf("hidden files should not be visible by default:\n%s", screen)
	}
	if strings.Index(screen, "zeta/") > strings.Index(screen, "main.go") {
		t.Fatalf("directories must be sorted before files:\n%s", screen)
	}
	if strings.Index(screen, "alpha/") > strings.Index(screen, "zeta/") {
		t.Fatalf("directories must be sorted alphabetically:\n%s", screen)
	}

	// Row 0 is "..", row 1 is "alpha/". Move down to alpha/ and enter via Enter.
	h.Press("down")
	if highlighted != filepath.Join(root, "alpha") {
		t.Fatalf("highlighted = %q, want alpha", highlighted)
	}
	h.Press("enter")
	h.ExpectText("inside.go")
	if h.Contains("zeta/") {
		t.Fatalf("expected to be inside alpha/, still saw root:\n%s", h.PlainText())
	}

	// Select inside.go (row 0 is "..", row 1 is "inside.go").
	h.Press("down")
	h.Press("enter")
	if want := filepath.Join(root, "alpha", "inside.go"); selected != want {
		t.Fatalf("selected = %q, want %q", selected, want)
	}

	// Navigate back to parent via Backspace; cursor should restore onto alpha/.
	h.Press("backspace")
	h.ExpectText("zeta/")
	if highlighted != filepath.Join(root, "alpha") {
		t.Fatalf("after Backspace highlighted = %q, want %q", highlighted, filepath.Join(root, "alpha"))
	}

	// Enter alpha/ via Right arrow, then exit via ".." entry on Enter.
	h.Press("right")
	h.ExpectText("inside.go")
	h.Press("enter") // row 0 is ".."
	h.ExpectText("zeta/")

	// Enter alpha/ again and return via Left arrow.
	h.Press("right")
	h.ExpectText("inside.go")
	h.Press("left")
	h.ExpectText("zeta/")

	// Toggle hidden files with '.'.
	h.Type(".")
	h.ExpectText(".secret")
	h.ExpectText(".hidden_dir/")
	h.Type(".")
	if h.Contains(".secret") {
		t.Fatalf("hidden files should hide again after toggling '.':\n%s", h.PlainText())
	}
}

func TestFilePickerExtensionFilterAndDimmedFiles(t *testing.T) {
	root := setupFilePickerDir(t)
	var selected string

	h := matrixtest.Render(t, m.FilePicker(m.FilePickerProps{
		Dir:               root,
		AllowedExtensions: []string{"GO", ".md"}, // mixed case + optional leading dot
		Height:            12,
		AutoFocus:         true,
		OnSelect:          func(p string) { selected = p },
	}), matrixtest.WithSize(72, 16))

	// Non-matching notes.txt is still shown (dimmed) and non-selectable.
	h.ExpectText("notes.txt")
	h.ExpectText("main.go")
	h.ExpectText("README.md")

	// Verify notes.txt is painted with AttrDim while main.go is not dimmed.
	findCell := func(substr string) m.Cell {
		t.Helper()
		for y, line := range strings.Split(h.PlainText(), "\n") {
			if left, _, ok := strings.Cut(line, substr); ok {
				return h.Screen().At(m.StringWidth(left), y)
			}
		}
		t.Fatalf("substring %q not found on screen:\n%s", substr, h.PlainText())
		return m.Cell{}
	}
	if !findCell("notes.txt").Attrs.Has(m.AttrDim) {
		t.Fatalf("expected non-matching notes.txt to be rendered dimmed:\n%s", h.PlainText())
	}
	if findCell("main.go").Attrs.Has(m.AttrDim) {
		t.Fatalf("expected matching main.go not to be dimmed:\n%s", h.PlainText())
	}

	// Row order: 0="..", 1="alpha/", 2="zeta/", 3="main.go", 4="notes.txt", 5="README.md".
	for range 4 {
		h.Press("down")
	}
	h.Press("enter")
	if selected != "" {
		t.Fatalf("non-matching extension .txt should not be selectable, got %q", selected)
	}
	h.Press("right")
	if selected != "" {
		t.Fatalf("non-matching extension .txt should not be selectable on Right, got %q", selected)
	}

	// Move down to README.md and select.
	h.Press("down")
	h.Press("enter")
	if want := filepath.Join(root, "README.md"); selected != want {
		t.Fatalf("selected = %q, want %q", selected, want)
	}
}

func TestFilePickerDirAllowedAndSymlink(t *testing.T) {
	root := setupFilePickerDir(t)

	// Create a symlink to directory "alpha" to verify symlink-aware os.Stat dir detection.
	linkPath := filepath.Join(root, "link_alpha")
	symlinkOK := os.Symlink(filepath.Join(root, "alpha"), linkPath) == nil

	var selected string
	h := matrixtest.Render(t, m.FilePicker(m.FilePickerProps{
		Dir:         root,
		DirAllowed:  true,
		FileAllowed: false,
		Height:      12,
		AutoFocus:   true,
		OnSelect:    func(p string) { selected = p },
	}), matrixtest.WithSize(72, 16))

	if symlinkOK {
		h.ExpectText("link_alpha/")
	}

	// Row 1 is "alpha/". Pressing Right enters it; Backspace returns; Enter selects it.
	h.Press("down")
	h.Press("right")
	h.ExpectText("inside.go")
	if selected != "" {
		t.Fatalf("Right should traverse dir without selecting, got %q", selected)
	}
	h.Press("backspace")
	h.ExpectText("zeta/")
	h.Press("enter")
	if want := filepath.Join(root, "alpha"); selected != want {
		t.Fatalf("Enter with DirAllowed should select dir, got %q want %q", selected, want)
	}

	// Files are not selectable when FileAllowed=false and DirAllowed=true.
	selected = ""
	h.Press("end") // README.md (file)
	h.Press("enter")
	if selected != "" {
		t.Fatalf("file should not be selectable when FileAllowed=false, got %q", selected)
	}
}

func TestFilePickerFuzzyFilter(t *testing.T) {
	root := setupFilePickerDir(t)
	var selected string

	h := matrixtest.Render(t, m.FilePicker(m.FilePickerProps{
		Dir:       root,
		Height:    12,
		AutoFocus: true,
		OnSelect:  func(p string) { selected = p },
	}), matrixtest.WithSize(64, 14))

	h.Type("/")
	h.Type("mgo")
	h.ExpectText("main.go")
	if h.Contains("zeta/") {
		t.Fatalf("expected fuzzy filter to hide non-matching zeta/:\n%s", h.PlainText())
	}
	// Enter returns focus to filtered list; Enter again selects top match.
	h.Press("enter")
	h.Press("enter")
	if want := filepath.Join(root, "main.go"); selected != want {
		t.Fatalf("selected = %q, want %q", selected, want)
	}

	// Escape clears filter and restores full listing.
	h.Press("esc")
	h.ExpectText("zeta/")

	// Typing navigation keys ('h', 'l', '.', backspace, left/right) inside active filter must not leave directory.
	h.Type("/")
	h.Type("h.l")
	h.Press("left")
	h.Press("right")
	h.Press("backspace")
	h.Press("backspace")
	h.Press("backspace")
	h.Type("readme")
	h.ExpectText("README.md")
	h.Press("esc")
	h.ExpectText("alpha/")
}

func TestFormValidators(t *testing.T) {
	if err := m.ValidateNotEmpty()("   "); err == nil {
		t.Fatal("ValidateNotEmpty should reject whitespace")
	}
	if err := m.ValidateNotEmpty()("ok"); err != nil {
		t.Fatalf("ValidateNotEmpty rejected valid input: %v", err)
	}
	// Multi-byte UTF-8 rune counting: "héllo" is 5 runes (6 bytes).
	if err := m.ValidateMinLength(6)("héllo"); err == nil {
		t.Fatal("ValidateMinLength should count runes, not bytes")
	}
	if err := m.ValidateMinLength(5)("héllo"); err != nil {
		t.Fatalf("ValidateMinLength(5) rejected 5-rune string: %v", err)
	}
	if err := m.ValidateMaxLength(5)("héllo"); err != nil {
		t.Fatalf("ValidateMaxLength(5) rejected 5-rune string: %v", err)
	}
	if err := m.ValidateMaxLength(4)("héllo"); err == nil {
		t.Fatal("ValidateMaxLength(4) should reject 5-rune string")
	}
	if err := m.ValidateLength(2, 4)("a"); err == nil {
		t.Fatal("ValidateLength(2,4) should reject len 1")
	}
	if err := m.ValidateLength(2, 4)("abc"); err != nil {
		t.Fatalf("ValidateLength(2,4) rejected len 3: %v", err)
	}
	if err := m.ValidateLength(2, 4)("abcde"); err == nil {
		t.Fatal("ValidateLength(2,4) should reject len 5")
	}
	if err := m.ValidateOneOf("dev", "staging", "prod")("prod"); err != nil {
		t.Fatalf("ValidateOneOf rejected valid choice: %v", err)
	}
	if err := m.ValidateOneOf("dev", "staging", "prod")("local"); err == nil {
		t.Fatal("ValidateOneOf should reject invalid choice")
	}
}

func TestFormInteractiveWizardTUI(t *testing.T) {
	var (
		name      string
		useCustom bool
		host      string
		env       string
		addons    []string
		completed bool
		canceled  bool
	)

	form := m.NewForm(
		m.NewFormGroup(
			m.NewFieldInput().
				Key("name").
				Title("Project Name").
				Description("Enter a short name").
				Placeholder("my-app").
				Value(&name).
				Validate(func(s string) error {
					if err := m.ValidateNotEmpty()(s); err != nil {
						return err
					}
					return m.ValidateMinLength(3)(s)
				}),
			m.NewFieldConfirm().
				Key("custom").
				Title("Custom Host?").
				Affirmative("Enable").
				Negative("Skip").
				Value(&useCustom),
		).Title("Basics"),
		m.NewFormGroup(
			m.NewFieldInput().
				Key("host").
				TitleFunc(func() string { return "Host for " + name }).
				Value(&host).
				Validate(m.ValidateNotEmpty()),
		).Title("Server").HideWhen(func() bool { return !useCustom }),
		m.NewFormGroup(
			m.NewFieldSelect[string]().
				Key("env").
				Title("Target Environment").
				OptionsFunc(func() []m.Choice[string] {
					if useCustom {
						return []m.Choice[string]{
							{Label: "Custom Prod", Value: "custom-prod"},
							{Label: "Custom Dev", Value: "custom-dev"},
						}
					}
					return []m.Choice[string]{
						{Label: "Cloud Prod", Value: "cloud-prod"},
					}
				}).
				Value(&env).
				Validate(m.ValidateNotEmpty()),
			m.NewFieldMultiSelect[string]().
				Key("addons").
				Title("Add-ons").
				Options(
					m.Choice[string]{Label: "Metrics", Value: "metrics"},
					m.Choice[string]{Label: "Tracing", Value: "tracing"},
					m.Choice[string]{Label: "Audit", Value: "audit"},
				).
				Limit(2).
				Value(&addons),
		).Title("Deploy"),
	).WithTitle("Setup Wizard").WithSubmitLabel("Launch")

	h := matrixtest.Render(t, form.View(
		func() { completed = true },
		func() { canceled = true },
	), matrixtest.WithSize(72, 24))

	// Initially useCustom=false so Server group is hidden -> Step 1 of 2.
	h.ExpectText("Setup Wizard")
	h.ExpectText("Step 1 of 2")
	h.ExpectText("Project Name")

	// Submitting empty input triggers validation error and stays on Step 1.
	h.Press("enter")
	h.ExpectText("value cannot be empty")
	h.ExpectText("Step 1 of 2")

	// Too-short input fails min-length validator.
	h.Type("go")
	h.Press("enter")
	h.ExpectText("must be at least 3 characters")

	// Valid name clears error and moves focus to Confirm field on Enter.
	h.Type("pher")
	if name != "gopher" {
		t.Fatalf("name = %q, want gopher", name)
	}
	if h.Contains("must be at least") {
		t.Fatalf("error should clear after editing:\n%s", h.PlainText())
	}
	h.Press("enter")

	// Toggle custom host with Right arrow -> Server group unhides live -> Step 1 of 3!
	h.Press("right")
	if !useCustom {
		t.Fatal("expected useCustom to be true after pressing Right on FieldConfirm")
	}
	h.ExpectText("Step 1 of 3")

	// Tab out of FieldConfirm directly to "Next" button and press Enter.
	h.Press("tab")
	h.Press("enter")

	// Now on Step 2 of 3 ("Server") with dynamic TitleFunc showing "Host for gopher".
	h.ExpectText("Step 2 of 3")
	h.ExpectText("Host for gopher")
	h.Press("enter")
	h.ExpectText("value cannot be empty")
	h.Type("api.internal")
	h.Press("enter")

	// Now on Step 3 of 3 ("Deploy") with dynamic OptionsFunc showing Custom options.
	h.ExpectText("Step 3 of 3")
	h.ExpectText("Target Environment")
	h.ExpectText("Launch")

	// Open Select dropdown, pick "Custom Prod", close.
	h.Press("enter")
	h.ExpectText("Custom Prod")
	h.Press("enter")
	if env != "custom-prod" {
		t.Fatalf("env = %q, want custom-prod", env)
	}

	// Tab into MultiSelect: toggle Metrics and Tracing; Audit hits Limit(2) and cannot be selected.
	h.Press("tab")
	h.Press("space") // Metrics
	h.Press("down")
	h.Press("space") // Tracing
	h.Press("down")
	h.Press("space") // Audit (blocked by Limit(2))
	if !slices.Equal(addons, []string{"metrics", "tracing"}) {
		t.Fatalf("addons = %v, want [metrics tracing]", addons)
	}

	// Tab to Back, then Tab to Launch and submit.
	h.Press("tab") // Back
	h.Press("tab") // Launch
	h.Press("enter")

	if !completed || canceled {
		t.Fatalf("completed=%v canceled=%v, want completed=true canceled=false\n%s", completed, canceled, h.PlainText())
	}
	if name != "gopher" || host != "api.internal" || env != "custom-prod" {
		t.Fatalf("unexpected values: name=%q host=%q env=%q", name, host, env)
	}
}

func TestFormHideWhenSkipsHiddenGroupAndCancel(t *testing.T) {
	var (
		name      string
		skipExtra = true
		extra     string
		done      bool
		canceled  bool
	)
	form := m.NewForm(
		m.NewFormGroup(
			m.NewFieldNote().
				Title("Welcome").
				Description("Press Begin to start").
				NextLabel("Begin"),
		),
		m.NewFormGroup(
			m.NewFieldInput().Key("name").Title("Name").Value(&name).Validate(m.ValidateNotEmpty()),
		),
		m.NewFormGroup(
			m.NewFieldInput().Key("extra").Title("Hidden Step").Value(&extra).Validate(m.ValidateNotEmpty()),
		).HideWhen(func() bool { return skipExtra }),
	)

	h := matrixtest.Render(t, form.View(
		func() { done = true },
		func() { canceled = true },
	), matrixtest.WithSize(64, 18))

	// Step 1 is FieldNote-only: Next button uses NextLabel("Begin") and auto-focuses.
	h.ExpectText("Welcome")
	h.ExpectText("Begin")
	h.Press("enter")

	// Step 2 is Name (last visible group because step 3 is hidden).
	h.ExpectText("Name")
	h.ExpectText("Submit")
	h.Type("Ada")
	h.Press("enter")
	if !done || name != "Ada" || extra != "" {
		t.Fatalf("done=%v name=%q extra=%q", done, name, extra)
	}

	// Verify Escape invokes onCancel.
	h.Press("esc")
	if !canceled {
		t.Fatal("expected Escape to trigger onCancel")
	}
}

func TestFormAccessibleAllFieldsEndToEnd(t *testing.T) {
	dir := setupFilePickerDir(t)

	var (
		username string
		bio      string
		region   string
		tags     []string
		confirm  bool
		picked   string
		secret   string
	)
	username = "defaultuser"

	form := m.NewForm(
		m.NewFormGroup(
			m.NewFieldNote().
				Key("intro").
				Title("Onboarding").
				DescriptionFunc(func() string { return "Configuring " + username }).
				NextLabel("proceed"),
		),
		m.NewFormGroup(
			m.NewFieldInput().
				Key("username").
				Title("Username").
				Value(&username).
				Validate(m.ValidateLength(3, 12)),
			m.NewFieldText().
				Key("bio").
				Title("Bio").
				Value(&bio).
				Validate(m.ValidateNotEmpty()),
			m.NewFieldSelect[string]().
				Key("region").
				TitleFunc(func() string { return "Region for " + username }).
				OptionsFunc(func() []m.Choice[string] {
					return []m.Choice[string]{
						{Label: "US East", Value: "us-east"},
						{Label: "EU West", Value: "eu-west", Disabled: true},
						{Label: "AP South", Value: "ap-south"},
					}
				}).
				Value(&region).
				Validate(m.ValidateOneOf("us-east", "ap-south")),
			m.NewFieldMultiSelect[string]().
				Key("tags").
				Title("Tags").
				Options(
					m.Choice[string]{Label: "Go", Value: "go"},
					m.Choice[string]{Label: "Rust", Value: "rust"},
					m.Choice[string]{Label: "Zig", Value: "zig"},
				).
				Limit(2).
				Value(&tags),
			m.NewFieldConfirm().
				Key("confirm").
				Title("Include Secret Step?").
				Affirmative("Yes").
				Negative("No").
				Value(&confirm),
			m.NewFieldFilePicker().
				Key("config").
				Title("Config File").
				Dir(dir).
				AllowedExtensions(".go", ".md").
				Value(&picked).
				Validate(m.ValidateNotEmpty()),
		).Title("Profile"),
		m.NewFormGroup(
			m.NewFieldInput().
				Key("secret").
				Title("API Token").
				Password(true).
				Value(&secret).
				Validate(m.ValidateNotEmpty()),
		).Title("Credentials").HideWhen(func() bool { return !confirm }),
	).WithTitle("CLI Setup").WithAccessible(true)

	// Scripted stdin exercising validation errors & retries for every field type.
	script := strings.Join([]string{
		"",             // FieldNote: press Enter to proceed
		"ab",           // FieldInput: too short -> retry
		"alice",        // FieldInput: valid
		".",            // FieldText: empty -> ValidateNotEmpty fails -> retry
		"Line one",     // FieldText line 1
		"Line two",     // FieldText line 2
		".",            // FieldText terminator
		"9",            // FieldSelect: out of range -> retry
		"2",            // FieldSelect: disabled option -> retry
		"3",            // FieldSelect: AP South ("ap-south")
		"1,2,3",        // FieldMultiSelect: exceeds Limit(2) -> retry
		"1, 3, 1",      // FieldMultiSelect: deduplicates to [go, zig]
		"maybe",        // FieldConfirm: invalid -> retry
		"yes",          // FieldConfirm: true -> unhides Credentials group
		"missing.go",   // FieldFilePicker: does not exist -> retry
		"notes.txt",    // FieldFilePicker: wrong extension -> retry
		"alpha",        // FieldFilePicker: directory not allowed -> retry
		"main.go",      // FieldFilePicker: valid file relative to Dir
		"tok-12345678", // Hidden-until-confirmed Credentials group FieldInput
	}, "\n") + "\n"

	var out bytes.Buffer
	form.WithIO(strings.NewReader(script), &out)

	if err := form.Run(context.Background()); err != nil {
		t.Fatalf("accessible Form.Run failed: %v\noutput:\n%s", err, out.String())
	}

	if username != "alice" {
		t.Fatalf("username = %q, want alice", username)
	}
	if bio != "Line one\nLine two" {
		t.Fatalf("bio = %q, want two-line text", bio)
	}
	if region != "ap-south" {
		t.Fatalf("region = %q, want ap-south", region)
	}
	if !slices.Equal(tags, []string{"go", "zig"}) {
		t.Fatalf("tags = %v, want [go zig]", tags)
	}
	if !confirm {
		t.Fatal("confirm = false, want true")
	}
	if want := filepath.Join(dir, "main.go"); picked != want {
		t.Fatalf("picked = %q, want %q", picked, want)
	}
	if secret != "tok-12345678" {
		t.Fatalf("secret = %q, want tok-12345678", secret)
	}

	rendered := out.String()
	for _, substr := range []string{
		"CLI Setup",
		"Configuring defaultuser",
		"Press Enter to proceed",
		"Region for alice",
		"Error: must be between 3 and 12 characters",
		"Error: value cannot be empty",
		"Error: option 2 is disabled",
		"Error: select at most 2 item(s)",
		"Error: please answer yes or no",
		"Error: extension not allowed",
		"Error: path must be a file",
	} {
		if !strings.Contains(rendered, substr) {
			t.Fatalf("accessible output missing %q:\n%s", substr, rendered)
		}
	}
}

func TestFormAccessibleAutoDetectAndEOFText(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  []string
	}{
		{"ACCESSIBLE=1", []string{"ACCESSIBLE=1", "TERM=xterm-256color"}},
		{"TERM=dumb", []string{"TERM=dumb"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var note string
			var hiddenRan bool
			f := m.NewForm(
				m.NewFormGroup(
					m.NewFieldText().Title("Notes").Value(&note),
				),
				m.NewFormGroup(
					m.NewFieldInput().Title("Skipped").Validate(func(string) error {
						hiddenRan = true
						return errors.New("should not run")
					}),
				).HideWhen(func() bool { return true }),
			)
			var out bytes.Buffer
			err := f.Run(
				context.Background(),
				m.WithEnv(tc.env),
				m.WithIO(strings.NewReader("alpha\nbeta"), &out), // terminated by EOF without '.'
			)
			if err != nil {
				t.Fatalf("Run failed: %v", err)
			}
			if note != "alpha\nbeta" {
				t.Fatalf("note = %q, want %q", note, "alpha\nbeta")
			}
			if hiddenRan {
				t.Fatal("hidden group should not run in accessible mode")
			}
		})
	}
}

func TestFormAccessibleContextCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var val string
	var out bytes.Buffer
	err := m.NewForm(
		m.NewFormGroup(m.NewFieldInput().Title("Name").Value(&val)),
	).WithAccessible(true).WithIO(strings.NewReader("Alice\n"), &out).Run(ctx)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestFormRunLiveInlineMode(t *testing.T) {
	term := matrixtest.NewTerminal(60, 14)
	var name string
	f := m.NewForm(
		m.NewFormGroup(
			m.NewFieldInput().Title("Project").Value(&name).Validate(m.ValidateNotEmpty()),
		),
	).WithAccessible(false)

	done := make(chan error, 1)
	go func() {
		done <- f.Run(
			context.Background(),
			m.WithTerminal(term),
			m.WithoutProbe(),
			m.WithEnv([]string{"TERM=xterm-256color"}),
		)
	}()

	// Wait briefly for mount then type input and press Enter to submit.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(term.Output(), "Project") {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	term.PushInput([]byte("matrix\r"))

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Form.Run live failed: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Form.Run live timed out")
	}
	if term.AltScreen() {
		t.Fatal("expected Form.Run to default to inline mode (not alt screen)")
	}
	if name != "matrix" {
		t.Fatalf("name = %q, want matrix", name)
	}
}

func TestFormRunLiveAbortReturnsErrFormAborted(t *testing.T) {
	term := matrixtest.NewTerminal(60, 14)
	var name string
	f := m.NewForm(
		m.NewFormGroup(
			m.NewFieldInput().Title("AbortMe").Value(&name),
		),
	).WithAccessible(false)

	done := make(chan error, 1)
	go func() {
		done <- f.Run(
			context.Background(),
			m.WithTerminal(term),
			m.WithoutProbe(),
			m.WithEnv([]string{"TERM=xterm-256color"}),
		)
	}()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(term.Output(), "AbortMe") {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	term.PushInput([]byte{0x1b}) // Escape

	select {
	case err := <-done:
		if !errors.Is(err, m.ErrFormAborted) {
			t.Fatalf("err = %v, want ErrFormAborted", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Form.Run abort timed out")
	}
}

func TestFormTextAndFilePickerTUI(t *testing.T) {
	dir := setupFilePickerDir(t)
	var (
		notes  string
		chosen string
		done   bool
	)

	form := m.NewForm(
		m.NewFormGroup(
			m.NewFieldText().
				Key("notes").
				Title("Release Notes").
				Rows(3).
				ShowLineNumbers(true).
				Value(&notes).
				Validate(m.ValidateNotEmpty()),
		).Title("Notes"),
		m.NewFormGroup(
			m.NewFieldFilePicker().
				Key("file").
				Title("Pick Go File").
				Dir(dir).
				AllowedExtensions(".go").
				Value(&chosen).
				Validate(m.ValidateNotEmpty()),
		).Title("Attachment"),
	)

	h := matrixtest.Render(t, form.View(func() { done = true }, nil), matrixtest.WithSize(72, 22))
	h.ExpectText("Release Notes")
	h.Type("v1.0")
	h.Press("enter")
	h.Type("ship it")
	// Ctrl+Enter submits FieldText and advances to Attachment step.
	h.Press("ctrl+enter")
	if notes != "v1.0\nship it" {
		t.Fatalf("notes = %q, want two lines", notes)
	}

	h.ExpectText("Pick Go File")
	h.ExpectText("main.go")
	// Row order: 0="..", 1="alpha/", 2="zeta/", 3="main.go".
	for range 3 {
		h.Press("down")
	}
	h.Press("enter")
	if want := filepath.Join(dir, "main.go"); chosen != want {
		t.Fatalf("chosen = %q, want %q", chosen, want)
	}
	h.ExpectText("✓ " + chosen)

	// Tab to Back, then Submit, and press Enter.
	h.Press("tab")
	h.Press("tab")
	h.Press("enter")
	if !done {
		t.Fatalf("expected form to complete:\n%s", h.PlainText())
	}
}

func TestFormBackNavigationStrictModeAndSelectEscape(t *testing.T) {
	var (
		step1Val string
		choice   string
		canceled bool
		done     bool
	)
	form := m.NewForm(
		m.NewFormGroup(
			m.NewFieldNote().Key("n").Title("Info").Description("Fill below"),
			m.NewFieldInput().Key("first").Title("First").Password(true).Value(&step1Val).Validate(m.ValidateNotEmpty()),
		).Title("Step One"),
		m.NewFormGroup(
			m.NewFieldSelect[string]().Key("choice").Title("Pick").Options(
				m.Choice[string]{Label: "Alpha", Value: "a"},
				m.Choice[string]{Label: "Bravo", Value: "b"},
			).Value(&choice),
		).Title("Step Two"),
	)

	h := matrixtest.Render(t, form.View(
		func() { done = true },
		func() { canceled = true },
	), matrixtest.WithSize(64, 18), matrixtest.WithRootOptions(m.WithStrictMode()))

	// FieldNote is skipped for focus so password FieldInput receives typing directly and masks it.
	h.Type("secret")
	if step1Val != "secret" {
		t.Fatalf("step1Val = %q, want secret", step1Val)
	}
	if h.Contains("secret") {
		t.Fatalf("password input leaked plaintext:\n%s", h.PlainText())
	}
	h.ExpectText("••••••")
	h.Press("enter")

	// Now on Step Two: open Select dropdown, press Escape -> closes dropdown ONLY (no form cancel).
	h.ExpectText("Step Two")
	h.Press("enter")
	h.ExpectText("Bravo")
	h.Press("esc")
	if canceled {
		t.Fatal("Escape inside open Select dropdown should not cancel Form")
	}
	if h.Contains("Bravo") {
		t.Fatalf("Select dropdown should close on Escape:\n%s", h.PlainText())
	}

	// Tab to Back button and press Enter -> returns to Step One keeping step1Val.
	h.Press("tab")
	h.Press("enter")
	h.ExpectText("Step One")
	h.ExpectText("••••••")

	// Advance forward again and submit.
	h.Press("enter")
	h.ExpectText("Step Two")
	h.Press("tab") // Back
	h.Press("tab") // Submit
	h.Press("enter")
	if !done || canceled {
		t.Fatalf("done=%v canceled=%v", done, canceled)
	}
}

func TestFilePickerDirPropUpdateAndStrictMode(t *testing.T) {
	dirA := setupFilePickerDir(t)
	dirB := t.TempDir()
	if err := os.WriteFile(filepath.Join(dirB, "brand_new.go"), []byte("package b\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	h := matrixtest.Render(t, m.FilePicker(m.FilePickerProps{
		Dir:       dirA,
		Height:    10,
		AutoFocus: true,
	}), matrixtest.WithSize(60, 12), matrixtest.WithRootOptions(m.WithStrictMode()))
	h.ExpectText("main.go")

	// Updating Dir prop navigates to dirB cleanly.
	h.ReRender(m.FilePicker(m.FilePickerProps{
		Dir:       dirB,
		Height:    10,
		AutoFocus: true,
	}))
	h.ExpectText("brand_new.go")
	if h.Contains("zeta/") {
		t.Fatalf("expected Dir prop update to replace listing:\n%s", h.PlainText())
	}
}

func TestFormAccessibleDirOnlyFilePickerAndFieldKeys(t *testing.T) {
	dir := setupFilePickerDir(t)
	var pickedDir string

	fields := []m.FormField{
		m.NewFieldInput().Key("k_in"),
		m.NewFieldText().Key("k_txt"),
		m.NewFieldSelect[string]().Key("k_sel"),
		m.NewFieldMultiSelect[string]().Key("k_msel"),
		m.NewFieldConfirm().Key("k_cfm"),
		m.NewFieldFilePicker().Key("k_fp").Title("Output Dir").Dir(dir).DirAllowed(true).FileAllowed(false).Value(&pickedDir),
		m.NewFieldNote().Key("k_note"),
	}
	wantKeys := []string{"k_in", "k_txt", "k_sel", "k_msel", "k_cfm", "k_fp", "k_note"}
	for i, f := range fields {
		if got := f.GetKey(); got != wantKeys[i] {
			t.Fatalf("field[%d].GetKey() = %q, want %q", i, got, wantKeys[i])
		}
	}

	var out bytes.Buffer
	err := m.NewForm(m.NewFormGroup(fields[5])).
		WithAccessible(true).
		WithIO(strings.NewReader("main.go\nalpha\n"), &out).
		Run(context.Background())
	if err != nil {
		t.Fatalf("dir-only accessible Run failed: %v\n%s", err, out.String())
	}
	if want := filepath.Join(dir, "alpha"); pickedDir != want {
		t.Fatalf("pickedDir = %q, want %q", pickedDir, want)
	}
	if !strings.Contains(out.String(), "Error: path must be a directory") {
		t.Fatalf("expected directory-only rejection message:\n%s", out.String())
	}
}

func TestFormUnifiedConfirmMultiSelectMarkdownAndBuilders(t *testing.T) {
	var (
		handle   string
		secret   string
		notes    string
		region   string
		features []string
		proceed  bool
		done     bool
	)

	form := m.NewForm(
		m.NewFormGroup(
			m.NewFieldNote().
				Key("guide").
				Title("Deployment Guide").
				Markdown(true).
				Description("# Checklist\n\nUse **zero** `redundancy` and read [docs](https://example.com/docs).\n\n- Verify tests\n- Ship cleanly").
				NextLabel("Continue"),
		).Title("Intro"),
		m.NewFormGroup(
			m.NewFieldInput().
				Key("handle").
				Title("Handle").
				CharLimit(6).
				Suggestions("gopher", "golang").
				Value(&handle),
			m.NewFieldInput().
				Key("secret").
				Title("Passphrase").
				EchoNone(true).
				Value(&secret),
			m.NewFieldText().
				Key("notes").
				Title("Notes").
				Rows(3).
				SoftWrap(true).
				CharLimit(12).
				MaxLines(2).
				ExternalEditor(true).
				Value(&notes),
		).Title("Inputs"),
		m.NewFormGroup(
			m.NewFieldSelect[string]().
				Key("region").
				Title("Region").
				Filterable(true).
				Options(
					m.Choice[string]{Label: "US East", Value: "us-east"},
					m.Choice[string]{Label: "EU Central", Value: "eu-central"},
					m.Choice[string]{Label: "AP Tokyo", Value: "ap-tokyo"},
				).
				Value(&region),
			m.NewFieldMultiSelect[string]().
				Key("features").
				Title("Features").
				Filterable(true).
				MinSelect(2).
				Limit(2).
				Height(3).
				Options(
					m.Choice[string]{Label: "Alpha Cache", Value: "alpha"},
					m.Choice[string]{Label: "Beta Queue", Value: "beta"},
					m.Choice[string]{Label: "Gamma Metrics", Value: "gamma"},
				).
				Value(&features),
		).Title("Choices"),
		m.NewFormGroup(
			m.NewFieldConfirm().
				Key("proceed").
				Title("Deploy now?").
				Affirmative("Ship").
				Negative("Hold").
				Value(&proceed),
		).Title("Confirm"),
	).WithTitle("Unified Form")

	h := matrixtest.Render(t, form.View(func() { done = true }, nil), matrixtest.WithSize(72, 24))

	// 1. FieldNote with .Markdown(true) renders via native Markdown (heading, bold, inline code, list, OSC 8 link).
	h.ExpectText("Deployment Guide")
	h.ExpectText("Checklist")
	h.ExpectText("Verify tests")
	if h.Contains("**zero**") || h.Contains("[docs](") {
		t.Fatalf("expected Markdown syntax to be rendered, not raw:\n%s", h.PlainText())
	}
	foundLink := strings.Contains(h.Terminal().Output(), "\x1b]8;;https://example.com/docs\x1b\\")
	foundBold := false
	for y := range h.Screen().Height {
		for x := range h.Screen().Width {
			cell := h.Screen().At(x, y)
			if cell.Rune == 'z' && cell.Attrs.Has(m.AttrBold) {
				foundBold = true
			}
		}
	}
	if !foundLink || !foundBold {
		t.Fatalf("expected Markdown OSC 8 link (%v) and bold span (%v):\n%s", foundLink, foundBold, h.PlainText())
	}
	h.Press("enter") // Continue to Inputs step

	// 2. FieldInput pass-through: Suggestions (Tab accept) + CharLimit(6) + EchoNone(true).
	h.ExpectText("Handle")
	h.Type("gop")
	h.Press("tab") // accepts "gopher" suggestion (length 6)
	h.Type("XYZ")  // blocked by CharLimit(6)
	if handle != "gopher" {
		t.Fatalf("handle = %q, want gopher", handle)
	}
	h.Press("enter") // move to EchoNone FieldInput

	h.Type("topsecret")
	if secret != "topsecret" {
		t.Fatalf("secret = %q, want topsecret", secret)
	}
	if h.Contains("topsecret") || h.Contains("•") {
		t.Fatalf("EchoNone should display neither plaintext nor mask bullets:\n%s", h.PlainText())
	}
	h.Press("enter") // move to FieldText

	// 3. FieldText pass-through: MaxLines(2) + CharLimit(12).
	h.Type("abc")
	h.Press("enter")
	h.Type("def")
	h.Press("enter")    // blocked by MaxLines(2)
	h.Type("123456789") // clamped at CharLimit(12) -> "abc\ndef12345"
	if notes != "abc\ndef12345" {
		t.Fatalf("notes = %q, want %q", notes, "abc\ndef12345")
	}
	h.Press("ctrl+enter") // submit FieldText -> Choices step

	// 4. FieldSelect.Filterable(true) filters choices live inside dropdown.
	h.ExpectText("Region")
	h.Press("enter") // open Select
	h.Type("tok")
	h.ExpectText("AP Tokyo")
	if h.Contains("US East") {
		t.Fatalf("expected filterable FieldSelect to filter out US East:\n%s", h.PlainText())
	}
	h.Press("enter") // commit AP Tokyo
	if region != "ap-tokyo" {
		t.Fatalf("region = %q, want ap-tokyo", region)
	}

	// 5. FieldMultiSelect backed by MultiSelect: Filterable + MinSelect(2) + Limit(2) + Enter submit.
	h.Press("tab") // focus FieldMultiSelect
	h.ExpectText("Type or / to filter")
	h.Type("gam") // live fuzzy filter via MultiSelect!
	h.ExpectText("Gamma Metrics")
	if h.Contains("Alpha Cache") {
		t.Fatalf("expected filterable FieldMultiSelect to filter out Alpha Cache:\n%s", h.PlainText())
	}
	h.Press("space") // select Gamma Metrics (1/2)
	h.Press("enter") // blocked by MinSelect(2)
	h.ExpectText("Step 3 of 4")
	h.Press("esc")   // clear filter
	h.Press("space") // select Alpha Cache (2/2)
	h.ExpectText("2/2")
	h.Press("down")
	h.Press("space") // Beta Queue blocked by Limit(2)
	if !slices.Equal(features, []string{"gamma", "alpha"}) {
		t.Fatalf("features = %v, want [gamma alpha]", features)
	}
	h.Press("enter") // MinSelect(2) satisfied -> MultiSelect OnSubmit advances to Confirm step!

	// 6. FieldConfirm backed by Confirm: single-key 'y' selects Affirmative & submits form immediately!
	h.ExpectText("Deploy now?")
	h.ExpectText("Ship")
	h.ExpectText("Hold")
	h.Type("y")
	if !proceed || !done {
		t.Fatalf("expected 'y' on FieldConfirm to set proceed=true and submit form: proceed=%v done=%v\n%s", proceed, done, h.PlainText())
	}

	// 7. Accessible mode enforces FieldMultiSelect.MinSelect and FieldInput.CharLimit.
	var accVals []string
	var accName string
	accForm := m.NewForm(m.NewFormGroup(
		m.NewFieldInput().Title("Code").CharLimit(4).Value(&accName),
		m.NewFieldMultiSelect[string]().Title("Pick Two").MinSelect(2).Limit(2).Options(
			m.Choice[string]{Label: "One", Value: "1"},
			m.Choice[string]{Label: "Two", Value: "2"},
			m.Choice[string]{Label: "Three", Value: "3"},
		).Value(&accVals),
	)).WithAccessible(true)
	var accOut bytes.Buffer
	accForm.WithIO(strings.NewReader("toolong\nabcd\n1\n1,2\n"), &accOut)
	if err := accForm.Run(context.Background()); err != nil {
		t.Fatalf("accessible Run failed: %v\n%s", err, accOut.String())
	}
	if accName != "abcd" || !slices.Equal(accVals, []string{"1", "2"}) {
		t.Fatalf("accessible results: name=%q vals=%v", accName, accVals)
	}
	if !strings.Contains(accOut.String(), "Error: must be at most 4 character(s)") ||
		!strings.Contains(accOut.String(), "Error: select at least 2 item(s)") {
		t.Fatalf("missing expected accessible limit errors:\n%s", accOut.String())
	}
}
